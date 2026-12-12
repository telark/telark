package images_test

import (
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
)

const (
	healthJSON = `{"score":80,"reasons":["restarts"],"at":1}`
	hmget      = "hmget"
)

func TestListAndRepositoryCarryTheHealthScores(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, webPod(one, nginx127, one))
	e.mr.HSet(imagedata.UsageHealthKey, nginx, healthJSON, imagedata.RegistryField(nginx, digest(one)), healthJSON)
	rows := list(t, c).Data.Repositories
	if len(rows) != one || rows[none].Health == nil || mustJSON(t, rows[none].Health) != healthJSON {
		t.Errorf("rows = %+v, want the repository's score", rows)
	}
	data := repository(t, c).Data
	if len(data.Versions) != one || data.Versions[none].Health == nil || mustJSON(t, data.Versions[none].Health) != healthJSON {
		t.Errorf("versions = %+v, want the version's score", data.Versions)
	}
	if data.Health == nil || mustJSON(t, data.Health) != healthJSON {
		t.Errorf("repository health = %+v, want the repository's score", data.Health)
	}
}

func TestAnUnreadableHealthFailsTheRead(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, webPod(one, nginx127, one))
	e.rdb.AddHook(&hook{fail: on(hmget, imagedata.UsageHealthKey)})
	wantUnavailable(t, serve(t, c, imageshandler.ListImages, listURL, ""))
	wantUnavailable(t, serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), ""))
}

func TestAnEmptyListReadsNoHealth(t *testing.T) {
	e := newEnv(t)
	e.excluded = []string{nsShop}
	c := e.pass(t, webPod(one, nginx127, one))
	e.rdb.AddHook(&hook{fail: on(hmget, imagedata.UsageHealthKey)})
	if rows := list(t, c).Data.Repositories; len(rows) != none {
		t.Errorf("rows = %+v, want none", rows)
	}
}
