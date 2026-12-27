package store

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-astaro/internal/model"
)

// What a real database does not do on request: stop answering, or give the number to another process.
func TestDatabaseFailures(t *testing.T) {
	down := errors.New("connection refused")
	edit := func(d *model.Document) error {
		for _, o := range d.Objects {
			if c, ok := o.Data.(*model.Console); ok {
				c.Networks = []model.ID{"a"}
			}
		}
		return d.Put(model.Object{ID: "a", Kind: "host", Name: "A", Data: &model.Host{IPv4: netip.MustParseAddr("192.0.2.1")}})
	}
	number := func(m sqlmock.Sqlmock) *sqlmock.ExpectedQuery { return m.ExpectQuery("SELECT COALESCE") }
	current := func(m sqlmock.Sqlmock) *sqlmock.ExpectedQuery { return m.ExpectQuery("SELECT .* FROM `revisions`") }
	empty := func(m sqlmock.Sqlmock) {
		number(m).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
		current(m).WillReturnRows(sqlmock.NewRows([]string{"number"}))
		m.ExpectBegin()
	}
	for _, c := range []struct {
		name   string
		expect func(sqlmock.Sqlmock)
		want   error
	}{
		{"down before reading", func(m sqlmock.Sqlmock) { number(m).WillReturnError(down) }, down},
		{"down while reading", func(m sqlmock.Sqlmock) {
			number(m).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(3))
			current(m).WillReturnError(down)
		}, down},
		{"down while writing", func(m sqlmock.Sqlmock) {
			empty(m)
			m.ExpectExec("INSERT INTO `revisions`").WillReturnError(down)
			m.ExpectRollback()
		}, down},
		{"number taken by another process", func(m sqlmock.Sqlmock) {
			empty(m)
			m.ExpectExec("INSERT INTO `revisions`").WillReturnError(&driver.MySQLError{Number: 1062})
			m.ExpectRollback()
		}, ErrConflict},
	} {
		conn, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}),
			&gorm.Config{Logger: logger.Default.LogMode(logger.Silent), TranslateError: true})
		if err != nil {
			t.Fatal(err)
		}
		c.expect(mock)
		if r, err := (&Store{db}).Change("ana", "", edit); !errors.Is(err, c.want) || r.Number != 0 {
			t.Errorf("%s: revision %d, %v, want %v", c.name, r.Number, err, c.want)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		conn.Close()
	}
}
