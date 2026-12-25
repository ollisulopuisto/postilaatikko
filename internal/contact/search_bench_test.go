package contact

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// benchMailbox is a made-up mailbox: every mail is to "olli", and the other
// party is one of 20,000 people. Its size is POSTI_BENCH_MESSAGES (20,000);
// with POSTI_BENCH_DIR it is kept there and used again.
func benchMailbox(b *testing.B) *database.DB {
	b.Helper()
	count := 20_000
	if n, err := strconv.Atoi(os.Getenv("POSTI_BENCH_MESSAGES")); err == nil {
		count = n
	}
	dir := os.Getenv("POSTI_BENCH_DIR")
	if dir == "" {
		dir = b.TempDir()
	}
	db, err := database.Open(filepath.Join(dir, fmt.Sprintf("bench-%d.db", count)))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		b.Fatal(err)
	}
	var have int
	if err := db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&have); err != nil {
		b.Fatal(err)
	}
	if have == count {
		return db
	}
	exec := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			b.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id, name, email, imap_host, smtp_host, username) VALUES ('a', 'Olli', 'olli@example.test', 'i', 's', 'u')`)
	exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES ('f', 'a', 'Inbox', 'INBOX', 'inbox')`)
	given := []string{"Aino", "Eino", "Helmi", "Juhani", "Kaisa", "Liisa", "Maija", "Matti", "Niilo", "Pekka", "Ritva", "Sakari", "Tuula", "Veikko"}
	family := []string{"Aalto", "Heikkinen", "Järvinen", "Koskinen", "Laine", "Mäkinen", "Nieminen", "Rantanen", "Salonen", "Virtanen"}
	words := strings.Fields("kokous tilaus lasku raportti huomenna maanantai projekti suunnitelma kiitos olli tapaaminen liite osoite marraskuu aikataulu muistio")
	random := rand.New(rand.NewSource(1))
	person := func(i int) (string, string) {
		g, f := given[i%len(given)], family[(i/len(given))%len(family)]
		return g + " " + f, fmt.Sprintf("%s.%d@firma%d.example.test", strings.ToLower(g), i, i%300)
	}
	text := func(n int) string {
		var out strings.Builder
		for range n {
			out.WriteString(words[random.Intn(len(words))])
			out.WriteByte(' ')
		}
		return out.String()
	}
	tx, err := db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	insert, err := tx.Prepare(`INSERT INTO messages (id, account_id, folder_id, uid, thread_id, subject, from_name, from_email, to_list, cc_list, date, snippet, body_text, body_html) VALUES (?, 'a', 'f', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		b.Fatal(err)
	}
	start := time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range count {
		name, email := person(int(random.ExpFloat64()*3000) % 20_000)
		body := text(120)
		if _, err := insert.Exec(fmt.Sprintf("m%d", i), i+1, fmt.Sprintf("t%d", i/3), text(4), name, email,
			`[{"name":"Olli Esimerkki","address":"olli@example.test"}]`, `[]`, start.Add(time.Duration(i)*30*time.Minute),
			body[:80], body, "<p>"+strings.Repeat(body, 3)+"</p>"); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 20_000 {
		name, email := person(i)
		if _, err := tx.Exec(`INSERT INTO contact_records (id, source, kind, fn) VALUES (?, 'local', 'collected', ?)`, fmt.Sprintf("r%d", i), name); err != nil {
			b.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO contact_emails (record_id, email, send_count, last_used) VALUES (?, ?, ?, ?)`, fmt.Sprintf("r%d", i), email, i%40, start); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	return db
}

func BenchmarkSearch(b *testing.B) {
	store := NewStore(benchMailbox(b).DB)
	for _, query := range []string{"olli", "ma", "liisa", "liisa.1", "zz"} {
		b.Run("all/"+query, func(b *testing.B) {
			for b.Loop() {
				if _, err := store.Search(query, 10); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("mail/"+query, func(b *testing.B) {
			for b.Loop() {
				if _, err := store.searchMessageParticipants(query, 10); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
