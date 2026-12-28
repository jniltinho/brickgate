package server

import (
	"time"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/backup"
	"go-astaro/internal/store"
)

func (a *api) backups(c *echo.Context) error {
	list, err := a.s.Store.Backups()
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

func (a *api) createBackup(c *echo.Context) error {
	var in struct {
		Comment string `json:"comment"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	b, err := a.s.CreateBackup(who(c), in.Comment, false)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "create backup "+in.Comment, "accepted")
	return c.JSON(200, b)
}

func (a *api) deleteBackup(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	if err := a.s.Store.DeleteBackup(uint(id)); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "delete backup "+c.Param("id"), "accepted")
	return c.NoContent(204)
}

// backupFile is a POST, because the passphrase must not be in an address.
func (a *api) backupFile(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Passphrase string `json:"passphrase"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	at, file, err := a.s.BackupFile(uint(id), in.Passphrase)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "download backup "+c.Param("id"), "accepted")
	c.Response().Header().Set("Content-Disposition", `attachment; filename="go-astaro-`+at.Format("20060102-1504")+`.backup"`)
	return c.Blob(200, "application/octet-stream", file)
}

// restoreBackup shows what a restore would do and, with apply, does it.
func (a *api) restoreBackup(c *echo.Context) error {
	var in struct {
		ID         uint              `json:"id"`
		File       []byte            `json:"file"`
		Passphrase string            `json:"passphrase"`
		Cards      map[string]string `json:"cards"`
		Apply      bool              `json:"apply"`
	}
	if err := readUpTo(c, &in, 2*backup.MaxSize); err != nil {
		return err
	}
	content, err := a.s.OpenBackup(in.ID, in.File, in.Passphrase)
	if err != nil {
		return err
	}
	plan, err := a.s.PlanRestore(content, in.Cards)
	if err != nil || !in.Apply {
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"plan": plan})
	}
	username := who(c)
	r, err := a.s.RestoreBackup(username, source(c), plan)
	if err != nil {
		return err
	}
	a.s.Record(username, source(c), "restore the backup of "+time.UnixMilli(plan.At).Format(time.DateTime), "accepted")
	return c.JSON(200, map[string]any{"plan": plan, "revision": r})
}

// certificate never answers with the key.
func (a *api) certificate(c *echo.Context) error {
	uploaded, err := a.s.Store.Certificate()
	if err != nil {
		return err
	}
	out := map[string]any{"source": "own"}
	switch {
	case a.s.Machine.CertificateFile:
		out["source"] = "settings"
	case uploaded.Chain != "":
		out["source"] = "uploaded"
	}
	if pair, _ := a.s.Certificate(); pair != nil {
		x := pair.Leaf
		names := x.DNSNames
		for _, ip := range x.IPAddresses {
			names = append(names, ip.String())
		}
		out["subject"], out["issuer"], out["names"] = x.Subject.String(), x.Issuer.String(), names
		out["from"], out["until"] = x.NotBefore.UnixMilli(), x.NotAfter.UnixMilli()
	}
	return c.JSON(200, out)
}

func (a *api) putCertificate(c *echo.Context) error {
	var in store.Certificate
	if err := read(c, &in); err != nil {
		return err
	}
	if in.Chain == "" {
		in.Chain = "-" // only DELETE leaves none
	}
	if err := a.s.PutCertificate(in); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "upload the certificate of the console", "accepted")
	return c.NoContent(204)
}

func (a *api) deleteCertificate(c *echo.Context) error {
	if err := a.s.PutCertificate(store.Certificate{}); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "delete the uploaded certificate of the console", "accepted")
	return c.NoContent(204)
}
