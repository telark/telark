package harness_test

import (
	"slices"
	"strconv"
	"time"

	"github.com/telark/telark/internal/releases/tests/harness"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	audited = "audited"
	box     = "box"
	brief   = "brief"
	exec    = "exec"

	commandMarker = "saffron meadow command"
	objectGap     = "changed-while-not-watched"
	watchGap      = "watch-gap"
	proven        = "proven"
	whileAway     = "while-not-watched"

	// The exporter gives the API server 5 minutes to deliver before it judges a write.
	verdictLimit = 8 * time.Minute
	heartbeat    = 100 * time.Millisecond
)

// writeInsideAGap also opens a session, and returns the UID of the object that is still there after the gap.
func (s *suite) writeInsideAGap() string {
	s.Helper()
	s.startAll(audited)
	kept := s.deploy(web)
	s.awaitShown(string(kept.UID))
	s.env.Exec(s.T, audited, box, commandMarker)

	s.discovery.Stop(s.T, kill)
	client := s.env.Writer.AppsV1().Deployments(audited)
	kept.Annotations = map[string]string{noteKey: "changed"}
	if _, err := client.Update(s.Context(), kept, metav1.UpdateOptions{}); err != nil {
		s.Fatal(err)
	}
	s.deploy(brief)
	if err := client.Delete(s.Context(), brief, metav1.DeleteOptions{}); err != nil {
		s.Fatal(err)
	}
	s.since = time.Now().Add(-time.Second)
	s.discovery.Start(s.T)
	s.signOff(audited)
	return string(kept.UID)
}

// gapNamesItsWriter waits for the verdicts: the exporter knows the user only from the audit events.
func (s *suite) gapNamesItsWriter(uid string) {
	s.Helper()
	stop := s.beat()
	defer stop()
	want := []string{"create web", "update web", "create brief", "delete brief"}
	var verdicts map[string]*harness.Verdict
	harness.WaitUpTo(s.T, verdictLimit, "a verdict on each write", func() bool {
		verdicts = verdictsOf(s.exporter.Entries(s.T))
		return !slices.ContainsFunc(want, func(what string) bool { return verdicts[what] == nil })
	})
	for i, what := range want {
		v := verdicts[what]
		s.Logf("%s: %+v", what, *v)
		outcome := watchGap
		if i == none {
			outcome = proven
		}
		if v.Outcome != outcome || v.Author != harness.WriterName || i > none && !slices.Contains(v.Notes, whileAway) {
			s.Errorf("%s: verdict %+v, want %s by %s", what, *v, outcome, harness.WriterName)
		}
	}
	s.checkSession()
	s.checkObjectGaps(uid)
}

func (s *suite) deploy(name string) *appsv1.Deployment {
	s.Helper()
	made, err := object(kinds()[none], name)
	if err != nil {
		s.Fatal(err)
	}
	deployment := &appsv1.Deployment{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(made.Object, deployment); err != nil {
		s.Fatal(err)
	}
	saved, err := s.env.Writer.AppsV1().Deployments(audited).Create(s.Context(), deployment, metav1.CreateOptions{})
	if err != nil {
		s.Fatal(err)
	}
	return saved
}

func (s *suite) awaitShown(uid string) {
	s.Helper()
	harness.Wait(s.T, "the record of "+uid, func() bool { return s.exporter.History(s.T, audited).Shows(uid) })
}

// beat keeps the audit log moving: the exporter judges a write only once later events came in.
func (s *suite) beat() (stop func()) {
	s.Helper()
	end, done := make(chan struct{}), make(chan struct{})
	client, clock := s.env.Kube.CoreV1().ConfigMaps(audited), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "clock"}}
	clock, err := client.Create(s.Context(), clock, metav1.CreateOptions{})
	if err != nil {
		s.Fatal(err)
	}
	go func() {
		defer close(done)
		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for turn := none; ; turn++ {
			select {
			case <-end:
				return
			case <-tick.C:
				clock.Data = map[string]string{"turn": strconv.Itoa(turn)}
				next, err := client.Update(s.Context(), clock, metav1.UpdateOptions{})
				if err != nil {
					s.Errorf("keep the audit log moving: %v", err)
					return
				}
				clock = next
			}
		}
	}()
	return func() {
		close(end)
		<-done
	}
}

// verdictsOf are the last verdicts on the writer's requests, by verb and object.
func verdictsOf(entries []harness.Entry) map[string]*harness.Verdict {
	names, out := map[string]string{}, map[string]*harness.Verdict{}
	for _, e := range entries {
		switch {
		case e.Type == "audit" && e.Event.User == harness.WriterName && e.Event.Resource == workloads:
			names[e.Event.ID] = e.Event.Verb + " " + e.Event.Name
		case e.Verdict != nil && names[e.Verdict.Audit] != "":
			out[names[e.Verdict.Audit]] = e.Verdict
		default:
		}
	}
	return out
}

func (s *suite) checkSession() {
	s.Helper()
	var sessions []*harness.Access
	for _, e := range s.exporter.Entries(s.T) {
		if e.Access != nil {
			sessions = append(sessions, e.Access)
		}
	}
	if len(sessions) != one || sessions[none].User != harness.WriterName || sessions[none].Subresource != exec ||
		sessions[none].Namespace != audited || sessions[none].Pod != box || sessions[none].End.Before(sessions[none].Start) {
		s.Errorf("the sessions are %+v, want one exec by %s in %s", sessions, harness.WriterName, box)
	}
	for _, leak := range harness.FindInDir(s.T, s.exporter.Ledger, commandMarker) {
		s.Errorf("the command of the session is in %s as %s", leak.Where, leak.Form)
	}
}

// checkObjectGaps wants only the changed object told as missed: nothing else existed when discovery came back.
func (s *suite) checkObjectGaps(uid string) {
	s.Helper()
	var told []string
	for _, e := range s.exporter.History(s.T, audited).Entries {
		switch {
		case e.Gap == nil || e.Gap.Kind == "restart":
		case e.Gap.Kind == objectGap && e.Gap.UID == uid:
			told = append(told, e.Gap.UID)
		default:
			s.Errorf("unexpected gap: %+v", *e.Gap)
		}
	}
	if len(told) != one {
		s.Errorf("%d gaps tell of the changed object, want 1", len(told))
	}
}
