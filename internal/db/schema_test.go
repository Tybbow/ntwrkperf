package db

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"
)

// Le schéma s'applique sur une base neuve, puis une seconde fois sans rien changer ni échouer (chaque démarrage le rejoue).
// Une base de test qui a grandi version après version ne le prouve pas : une instruction placée avant la table qu'elle modifie
// y passe (la table existe déjà) et casse une installation neuve. C'est arrivé en 2.3.1 (users.hidden_views).
//
// Le test crée une base jetable sur le serveur de TEST_DATABASE_URL, puis la supprime. Sans le droit CREATEDB, il échoue en le
// disant : un test de schéma ignoré n'est pas un test réussi.
func TestSchemaOnEmptyDatabase(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	admin, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("ntwrkperf_schema_%d", time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatalf("création d'une base jetable impossible (droit CREATEDB ?) : %v", err)
	}
	t.Cleanup(func() { admin.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`) })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	for pass := 1; pass <= 2; pass++ {
		d, err := Open(u.String())
		if err != nil {
			t.Fatalf("passage %d sur une base neuve : %v", pass, err)
		}
		var tables, partitions int
		if err := d.QueryRowContext(context.Background(), `SELECT
				(SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN
					('domains', 'monitors', 'checks', 'checks_hourly', 'checks_daily', 'incidents', 'users', 'user_groups',
					 'app_settings', 'tls_reports', 'platform_samples', 'platform_events')),
				(SELECT count(*) FROM pg_inherits WHERE inhparent = 'checks'::regclass)`).Scan(&tables, &partitions); err != nil {
			t.Fatal(err)
		}
		d.Close()
		if tables != 12 || partitions == 0 {
			t.Fatalf("passage %d : %d tables principales sur 12, %d partitions de mesures", pass, tables, partitions)
		}
	}
}
