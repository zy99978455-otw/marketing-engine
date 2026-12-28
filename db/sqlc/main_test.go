package db

import (
	"context"
	"log"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const testDBSource = "postgresql://root:root@localhost:5434/marketing_db?sslmode=disable"

var testStore Store

func TestMain(m *testing.M) {
	connPool, err := pgxpool.New(context.Background(), testDBSource)
	if err != nil {
		log.Fatal("cannot connect to db:", err)
	}
	defer connPool.Close()

	if err := connPool.Ping(context.Background()); err != nil {
		log.Fatal("cannot ping db:", err)
	}

	testStore = NewStore(connPool)
	os.Exit(m.Run())
}
