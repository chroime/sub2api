//go:build unit

package repository

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	entmigrate "github.com/Wei-Shaw/sub2api/ent/migrate"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/service"
	dbmigrations "github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestGroupGrokForbiddenReplayPostgresMigrationRepositoryAndAuth(t *testing.T) {
	db := newBalancePrechargeTestDB(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `DROP TABLE groups,api_keys,users CASCADE;
 CREATE TABLE scheduler_outbox(event_type TEXT,account_id BIGINT,group_id BIGINT,payload JSONB,dedup_key TEXT UNIQUE);
 CREATE TABLE auth_cache_invalidation_outbox(cache_key TEXT NOT NULL);`)
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	require.NoError(t, entmigrate.Create(ctx, client.Schema, []*schema.Table{entmigrate.GroupsTable, entmigrate.UsersTable, entmigrate.APIKeysTable, entmigrate.UserAllowedGroupsTable}, entmigrate.WithForeignKeys(false)))
	legacy, err := client.Group.Create().SetName("legacy-grok-guard").SetPlatform(service.PlatformGrok).Save(ctx)
	require.NoError(t, err)
	user, err := client.User.Create().SetEmail("grok-guard@example.com").SetPasswordHash("isolated-test").Save(ctx)
	require.NoError(t, err)
	_, err = client.APIKey.Create().SetUserID(user.ID).SetGroupID(legacy.ID).SetName("guard-test").SetKey("isolated-grok-guard-key").Save(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `ALTER TABLE groups DROP COLUMN grok_forbidden_replay_config`)
	require.NoError(t, err)
	migration, err := dbmigrations.FS.ReadFile("296_group_grok_forbidden_replay.sql")
	require.NoError(t, err)
	for range 2 {
		_, err = db.ExecContext(ctx, string(migration))
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, `CREATE TRIGGER trg_groups_auth_cache_invalidation AFTER UPDATE OR DELETE ON groups FOR EACH ROW EXECUTE FUNCTION enqueue_group_auth_cache_invalidation()`)
	require.NoError(t, err)
	repo := newGroupRepositoryWithSQL(client, db)
	keyRepo := NewAPIKeyRepository(client, db)
	loaded, err := repo.GetByIDLite(ctx, legacy.ID)
	require.NoError(t, err)
	require.Nil(t, loaded.GrokForbiddenReplayConfig)
	policy := domain.DefaultGrokForbiddenReplayConfig()
	policy.Revision = "first"
	disabled := domain.CloneGrokForbiddenReplayConfig(&policy)
	disabled.Enabled = false
	disabled.Revision = "second"
	for _, update := range []*service.GrokForbiddenReplayConfig{&policy, disabled, nil} {
		loaded.GrokForbiddenReplayConfig = update
		require.NoError(t, repo.Update(ctx, loaded))
		roundtrip, err := repo.GetByIDLite(ctx, legacy.ID)
		require.NoError(t, err)
		require.Equal(t, update, roundtrip.GrokForbiddenReplayConfig)
		key, err := keyRepo.GetByKeyForAuth(ctx, "isolated-grok-guard-key")
		require.NoError(t, err)
		require.Equal(t, update, key.Group.GrokForbiddenReplayConfig)
		var count int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM auth_cache_invalidation_outbox`).Scan(&count))
		require.Equal(t, 1, count)
		_, err = db.ExecContext(ctx, `DELETE FROM auth_cache_invalidation_outbox`)
		require.NoError(t, err)
		require.NoError(t, repo.Update(ctx, loaded))
		require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM auth_cache_invalidation_outbox`).Scan(&count))
		require.Zero(t, count)
	}
	created := &service.Group{Name: "new-grok-guard", Platform: service.PlatformGrok, Status: service.StatusActive, SubscriptionType: service.SubscriptionTypeStandard, RateMultiplier: 1, GrokForbiddenReplayConfig: &policy}
	require.NoError(t, repo.Create(ctx, created))
	loaded, err = repo.GetByIDLite(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, &policy, loaded.GrokForbiddenReplayConfig)
}
