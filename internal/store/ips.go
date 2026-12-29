package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// IPSEvent is what intrusion prevention recognised in one minute: the same rule, between the same two, with the same end.
type IPSEvent struct {
	ID              uint64 `gorm:"primaryKey" json:"id"`
	Line            string `gorm:"size:64;uniqueIndex" json:"-"` // digest of what makes it another line
	At              int64  `gorm:"index" json:"at"`              // milliseconds, of the first
	Last            int64  `json:"last"`
	Count           uint64 `json:"count"`
	SID             uint32 `gorm:"column:sid;index" json:"sid"`
	Rev             uint32 `json:"rev"`
	Message         string `gorm:"size:500" json:"message"`
	RuleGroup       string `gorm:"size:20" json:"group"`
	Class           string `gorm:"size:100" json:"class,omitempty"`
	Protocol        string `gorm:"size:10" json:"protocol"`
	Source          string `gorm:"size:45" json:"source"`
	SourcePort      uint16 `json:"source_port,omitempty"` // of the first
	Destination     string `gorm:"size:45" json:"destination"`
	DestinationPort uint16 `json:"destination_port,omitempty"`
	Outcome         string `gorm:"size:10" json:"outcome"` // blocked, warned, missed
	Reason          string `gorm:"size:20" json:"reason,omitempty"`
}

// IPSAccount is the code of an account at snort.org, for its rules.
type IPSAccount struct {
	ID   uint   `gorm:"primaryKey" json:"-"`
	Code string `gorm:"size:100" json:"code,omitempty"`
}

// IPSAccount is empty without a code.
func (s *Store) IPSAccount() (IPSAccount, error) { return ipsAccount(s.db) }

func ipsAccount(tx *gorm.DB) (IPSAccount, error) {
	var a []IPSAccount
	if err := tx.Find(&a).Error; err != nil || len(a) == 0 {
		return IPSAccount{}, err
	}
	return a[0], nil
}

// PutIPSAccount replaces it; one without a code leaves none.
func (s *Store) PutIPSAccount(a IPSAccount) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		return putIPSAccount(tx, a)
	})
}

func putIPSAccount(tx *gorm.DB, a IPSAccount) error {
	if a.Code == "" {
		return tx.Where("id = 1").Delete(&IPSAccount{}).Error
	}
	a.ID = 1
	return tx.Save(&a).Error
}

// IPSSeen is the last event of the agent that is stored.
type IPSSeen struct {
	ID     uint64 `gorm:"primaryKey"`
	Number uint64
}

// IPSQuiet is how long a group of rules saw nothing.
type IPSQuiet struct {
	RuleGroup string `gorm:"primaryKey;size:20" json:"group"`
	Seconds   int64  `json:"seconds"`                         // of inspected traffic since its last alarm, or since what it does was changed
	Blocked   int64  `json:"blocked,omitempty"`               // milliseconds: since when it blocks by itself
	Of        string `gorm:"column:made_of;size:64" json:"-"` // digest of the settings that it was counted with
	At        int64  `json:"-"`                               // up to when it was counted, in milliseconds
}

// IPSQuiet gives them by their group.
func (s *Store) IPSQuiet() (map[string]IPSQuiet, error) {
	var list []IPSQuiet
	out := map[string]IPSQuiet{}
	err := s.db.Find(&list).Error
	for _, x := range list {
		out[x.RuleGroup] = x
	}
	return out, err
}

// PutIPSQuiet replaces one.
func (s *Store) PutIPSQuiet(x IPSQuiet) error { return s.db.Save(&x).Error }

// IPSHeard tells whether a group had an event since then.
func (s *Store) IPSHeard(group string, since int64) (bool, error) {
	var x []IPSEvent
	err := s.db.Select("id").Where("rule_group = ? AND last >= ?", group, since).Limit(1).Find(&x).Error
	return len(x) > 0, err
}

const keepIPS = 200_000

// digest joins those of a minute. The port of the server is the smaller one: the other is new for each connection.
func (e IPSEvent) digest() string {
	port := min(e.SourcePort, e.DestinationPort)
	b := sha256.Sum256([]byte(fmt.Sprint(e.At/60000, e.SID, " ", e.Source, " ", e.Destination, " ", e.Protocol, " ", port, " ", port == e.SourcePort, " ", e.Outcome, " ", e.Reason)))
	return hex.EncodeToString(b[:])
}

// IPSSeen gives the number of the last event that is stored.
func (s *Store) IPSSeen() (uint64, error) {
	var x []IPSSeen
	if err := s.db.Limit(1).Find(&x).Error; err != nil || len(x) == 0 {
		return 0, err
	}
	return x[0].Number, nil
}

// AddIPSEvents stores events up to a number, at most some lines of them, and tells how many events had no place.
func (s *Store) AddIPSEvents(list []IPSEvent, seen uint64, most int) (left uint64, _ error) {
	lines, order := map[string]*IPSEvent{}, []string{}
	for _, e := range list {
		e.Line = e.digest()
		x := lines[e.Line]
		if x == nil {
			if len(order) == most {
				left++
				continue
			}
			e.Last, e.Count = e.At, 0
			x = &e
			lines[e.Line], order = x, append(order, e.Line)
		}
		x.Count++
		x.At, x.Last = min(x.At, e.At), max(x.Last, e.At)
	}
	return left, s.db.Transaction(func(tx *gorm.DB) error {
		last := uint64(0)
		for _, line := range order {
			x := lines[line]
			r := tx.Model(&IPSEvent{}).Where("line = ?", line).Updates(map[string]any{"count": gorm.Expr("count + ?", x.Count), "last": x.Last})
			if r.Error != nil {
				return r.Error
			}
			if r.RowsAffected == 0 {
				if err := tx.Create(x).Error; err != nil {
					return err
				}
				last = x.ID
			}
		}
		if last > keepIPS {
			if err := tx.Where("id <= ?", last-keepIPS).Delete(&IPSEvent{}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&IPSSeen{ID: 1, Number: seen}).Error
	})
}

// TrimIPSEvents deletes what is older.
func (s *Store) TrimIPSEvents(oldest int64) error {
	return s.db.Where("at < ?", oldest).Delete(&IPSEvent{}).Error
}

// IPSQuery chooses events. Text is the number of a rule, a part of its message, or the beginning of an address.
type IPSQuery struct {
	Text, Group, Outcome string
	Before               uint64 // the ID of an event; 0: from the newest
}

// IPSEvents lists them, newest first.
func (s *Store) IPSEvents(x IPSQuery, limit int) ([]IPSEvent, error) {
	q := s.db.Order("id DESC").Limit(limit)
	if x.Before > 0 {
		q = q.Where("id < ?", x.Before)
	}
	if x.Group != "" {
		q = q.Where("rule_group = ?", x.Group)
	}
	if x.Outcome != "" {
		q = q.Where("outcome = ?", x.Outcome)
	}
	if t := strings.TrimSpace(x.Text); t != "" {
		like := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(t)
		sid, _ := strconv.ParseUint(t, 10, 32)
		q = q.Where("sid = ? OR message LIKE ? ESCAPE '!' OR source LIKE ? ESCAPE '!' OR destination LIKE ? ESCAPE '!'", sid, "%"+like+"%", like+"%", like+"%")
	}
	out := []IPSEvent{}
	return out, q.Find(&out).Error
}
