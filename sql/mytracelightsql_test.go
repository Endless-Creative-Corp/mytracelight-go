package mytracelightsql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"testing"

	mytracelightsql "github.com/Endless-Creative-Corp/mytracelight-go/sql"
	"github.com/Endless-Creative-Corp/mytracelight-go/sql/internal/fakedriver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_ErrorsWhenSystemUnrecognized(t *testing.T) {
	t.Parallel()
	fakedriver.Register("fake-ctx-open-req", fakedriver.NewCtx())
	_, err := mytracelightsql.Open("fake-ctx-open-req", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to autodetect db.system")
	assert.Contains(t, err.Error(), "fake-ctx-open-req")
}

func TestOpen_AutodetectsSystemFromDriverName(t *testing.T) {
	t.Parallel()
	fakedriver.Register("mysql", fakedriver.NewCtx())

	db, err := mytracelightsql.Open("mysql", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "INSERT INTO t VALUES (1)")
	require.NoError(t, err)
}

func TestOpenDB_RequiresDatabaseSystem(t *testing.T) {
	t.Parallel()
	conn := fakedriver.NewCtxConnector(fakedriver.NewCtx())
	_, err := mytracelightsql.OpenDB(conn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "WithDatabaseSystem is required")
}

func TestWrapDriver_RequiresDatabaseSystem(t *testing.T) {
	t.Parallel()
	_, err := mytracelightsql.WrapDriver(fakedriver.NewCtx())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "WithDatabaseSystem is required")
}

func TestWrapConnector_RequiresDatabaseSystem(t *testing.T) {
	t.Parallel()
	conn := fakedriver.NewCtxConnector(fakedriver.NewCtx())
	_, err := mytracelightsql.WrapConnector(conn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "WithDatabaseSystem is required")
}

func TestRegister_AutodetectsSystemFromName(t *testing.T) {
	t.Parallel()
	err := mytracelightsql.Register("postgres", fakedriver.NewCtx())
	require.NoError(t, err)

	db, err := sql.Open("mytracelightsql-postgres", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "SELECT 1")
	require.NoError(t, err)
}

func TestOpen_PassthroughContextDriver(t *testing.T) {
	t.Parallel()
	fakedriver.Register("fake-ctx-open", fakedriver.NewCtx())
	db, err := mytracelightsql.Open("fake-ctx-open", "",
		mytracelightsql.WithDatabaseSystem(mytracelightsql.SystemPostgreSQL),
		mytracelightsql.WithDatabaseName("appdb"),
		mytracelightsql.WithServerAddress("localhost", 5432),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	require.NoError(t, db.PingContext(ctx))

	_, err = db.ExecContext(ctx, "INSERT INTO t VALUES (1)")
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, "SELECT 1")
	require.NoError(t, err)
	_ = rows.Close()
}

func TestOpen_PassthroughLegacyDriver(t *testing.T) {
	t.Parallel()
	fakedriver.Register("fake-legacy-open", fakedriver.NewLegacy())
	db, err := mytracelightsql.Open("fake-legacy-open", "",
		mytracelightsql.WithDatabaseSystem("mysql"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "INSERT INTO t VALUES (1)")
	require.NoError(t, err)
	_, err = db.QueryContext(context.Background(), "SELECT 1")
	require.NoError(t, err)
}

func TestOpen_PropagatesDriverError(t *testing.T) {
	t.Parallel()
	drv := fakedriver.NewCtx()
	drv.SetFailure(fakedriver.ErrDriver)
	fakedriver.Register("fake-ctx-err", drv)
	db, err := mytracelightsql.Open("fake-ctx-err", "", mytracelightsql.WithDatabaseSystem("postgresql"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "INSERT INTO t VALUES (1)")
	require.ErrorIs(t, err, fakedriver.ErrDriver)
}

func TestRegister_WrappedDriverUsable(t *testing.T) {
	t.Parallel()
	err := mytracelightsql.Register("reg-ctx",
		fakedriver.NewCtx(),
		mytracelightsql.WithDatabaseSystem("postgresql"),
	)
	require.NoError(t, err)

	db, err := sql.Open("mytracelightsql-reg-ctx", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "SELECT 1")
	require.NoError(t, err)
}

func TestRegister_ErrorsWhenSystemUnrecognized(t *testing.T) {
	t.Parallel()
	// Unknown driver name and no explicit WithDatabaseSystem — Register must
	// error with an autodetect-miss message.
	err := mytracelightsql.Register("reg-missing", fakedriver.NewCtx())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to autodetect db.system")
}

func TestOpen_PassthroughMinimalDriver(t *testing.T) {
	t.Parallel()
	fakedriver.Register("fake-minimal-open", fakedriver.NewMinimal())
	db, err := mytracelightsql.Open("fake-minimal-open", "",
		mytracelightsql.WithDatabaseSystem("sqlite"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	_, err = db.ExecContext(ctx, "INSERT INTO t VALUES (1)")
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx, "SELECT 1")
	require.NoError(t, err)
	_ = rows.Close()
}

func TestOpen_MinimalDriverPropagatesStmtError(t *testing.T) {
	t.Parallel()
	drv := fakedriver.NewMinimal()
	drv.SetFailure(fakedriver.ErrDriver)
	fakedriver.Register("fake-minimal-err", drv)
	db, err := mytracelightsql.Open("fake-minimal-err", "", mytracelightsql.WithDatabaseSystem("sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "INSERT INTO t VALUES (1)")
	require.ErrorIs(t, err, fakedriver.ErrDriver)
}

func TestBeginTx_RejectsNonDefaultOptsOnLegacyDriver(t *testing.T) {
	t.Parallel()
	fakedriver.Register("fake-legacy-begintx", fakedriver.NewLegacy())
	db, err := mytracelightsql.Open("fake-legacy-begintx", "",
		mytracelightsql.WithDatabaseSystem("mysql"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())

	_, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "non-default TxOptions")

	_, err = db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "non-default TxOptions")
}

func TestOpenDB_PropagatesConnectorClose(t *testing.T) {
	t.Parallel()
	conn := fakedriver.NewCtxConnector(fakedriver.NewCtx())
	db, err := mytracelightsql.OpenDB(conn, mytracelightsql.WithDatabaseSystem("postgresql"))
	require.NoError(t, err)

	require.NoError(t, db.PingContext(context.Background()))
	require.NoError(t, db.Close())

	assert.Equal(t, 1, conn.CloseCount(),
		"mytracelightConnector.Close must delegate to the inner io.Closer")
}

func TestWrapConnector_LegacyDriverHidesDriverContext(t *testing.T) {
	t.Parallel()
	conn := fakedriver.NewLegacyConnector(fakedriver.NewLegacy())
	db, err := mytracelightsql.OpenDB(conn, mytracelightsql.WithDatabaseSystem("mysql"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, ok := db.Driver().(driver.DriverContext)
	assert.False(t, ok, "wrapper must not claim DriverContext when inner driver lacks it")
}

func TestWrapConnector_CtxDriverExposesDriverContext(t *testing.T) {
	t.Parallel()
	conn := fakedriver.NewCtxConnector(fakedriver.NewCtx())
	db, err := mytracelightsql.OpenDB(conn, mytracelightsql.WithDatabaseSystem("postgresql"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, ok := db.Driver().(driver.DriverContext)
	assert.True(t, ok, "wrapper must expose DriverContext when inner driver implements it")
}

func TestOpenDB_WrapsConnector(t *testing.T) {
	t.Parallel()
	connector, err := fakedriver.NewCtx().OpenConnector("")
	require.NoError(t, err)
	db, err := mytracelightsql.OpenDB(connector, mytracelightsql.WithDatabaseSystem("postgresql"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	_, err = db.ExecContext(context.Background(), "SELECT 1")
	require.NoError(t, err)
}
