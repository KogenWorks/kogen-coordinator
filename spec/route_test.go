//go:build spec

package spec_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/KogenAI/kogen-coordinator/route"
)

type steps struct {
	inputs      []string
	calls       []string
	passes      []string
	continuable bool
	cancel      context.CancelFunc
	cancelAt    int
	wrong       string
}

func (s *steps) call(name string) {
	s.calls = append(s.calls, name)
	if len(s.calls) == s.cancelAt {
		s.cancel()
	}
}

func (s *steps) next(fallback string) string {
	if len(s.inputs) == 0 {
		return fallback
	}
	in := s.inputs[0]
	s.inputs = s.inputs[1:]
	return in
}

func (s *steps) Verify(_ context.Context, builderPass bool) (int, bool, string, error) {
	s.call("verify")
	s.passes = append(s.passes, strconv.FormatBool(builderPass))
	n := len(s.passes)
	if s.next("green") == "red" {
		return n, false, "fix it", nil
	}
	return n, true, "", nil
}

func (s *steps) Review(_ context.Context, evidence int) (string, error) {
	s.call("review")
	if len(s.passes) > 0 && evidence != len(s.passes) && evidence != 99 {
		s.wrong = "review got stale evidence"
	}
	return "approval-" + strconv.Itoa(len(s.calls)), nil
}

func (s *steps) Continue(context.Context) (string, error) {
	s.call("continue")
	return "approval-continued", nil
}

func (s *steps) Continuable() bool { return s.continuable }

func (s *steps) Fresh(context.Context, string) (int, error) {
	s.call("fresh")
	return 99, nil
}

func (s *steps) Approved(context.Context) (string, error) {
	s.call("approved")
	return "approval-saved", nil
}

func (s *steps) Commit(_ context.Context, approval string, restart bool) (bool, error) {
	s.call("commit")
	saved := len(s.calls) > 1 && s.calls[len(s.calls)-2] == "approved"
	if approval == "" || restart == saved {
		s.wrong = "commit got approval " + approval + " restart " + strconv.FormatBool(restart)
	}
	drifted := s.next("landed") == "drifted"
	if drifted && !restart {
		return true, errors.New("refused")
	}
	return drifted, nil
}

type run struct {
	Inputs  []string
	Calls   []string
	Outcome string
}

func (w *world) route(s *steps, entry string) (string, bool, error) {
	ctx := w.data["ctx"].(context.Context)
	switch entry {
	case "cycle":
		return route.Cycle[int, string](ctx, s, true)
	case "commit_failed":
		err := route.Resume[int, string](ctx, s, route.StageCommitFailed)
		return "", err == nil, err
	case "review_only":
		s.continuable = true
		err := route.Resume[int, string](ctx, s, route.StageReviewOnly)
		return "", err == nil, err
	case "review":
		s.continuable = true
		err := route.Resume[int, string](ctx, s, route.StageReview)
		return "", err == nil, err
	}
	s.continuable = false
	err := route.Resume[int, string](ctx, s, route.StageReview)
	return "", err == nil, err
}

func (w *world) cycle(s *steps) {
	w.data["ctx"] = context.Background()
	feedback, landed, err := w.route(s, "cycle")
	w.data["steps"], w.data["feedback"], w.data["landed"], w.err = s, feedback, landed, err
}

func init() {
	bind(`the runs of the routing model`, func(w *world, _ []string) {
		b, err := os.ReadFile("model/traces/route.json")
		w.ok(err)
		var runs []run
		w.ok(json.Unmarshal(b, &runs))
		if len(runs) < 20 {
			w.t.Fatalf("only %d modelled runs", len(runs))
		}
		w.data["runs"] = runs
	})
	bind(`each run is routed with its recorded results`, func(w *world, _ []string) {
		var got []run
		for _, r := range w.data["runs"].([]run) {
			s := &steps{inputs: slices.Clone(r.Inputs[1:])}
			w.data["ctx"] = context.Background()
			feedback, landed, err := w.route(s, r.Inputs[0])
			outcome := "error"
			switch {
			case err != nil && err.Error() == "refused":
				outcome = "refused"
			case err == nil && landed:
				outcome = "landed"
			case err == nil && feedback == "fix it":
				outcome = "feedback"
			}
			if s.wrong != "" {
				outcome = s.wrong
			}
			got = append(got, run{r.Inputs, s.calls, outcome})
		}
		w.data["got"] = got
	})
	bind(`every run makes the modelled calls and ends the modelled way`, func(w *world, _ []string) {
		for i, r := range w.data["runs"].([]run) {
			g := w.data["got"].([]run)[i]
			w.equal(strings.Join(r.Inputs, " ")+" calls", strings.Join(g.Calls, ","), strings.Join(r.Calls, ","))
			w.equal(strings.Join(r.Inputs, " ")+" outcome", g.Outcome, r.Outcome)
		}
	})
	bind(`a candidate whose verification is red`, func(w *world, _ []string) { w.data["inputs"] = []string{"red"} })
	bind(`a candidate that drifts before every commit`, func(w *world, _ []string) {
		w.data["inputs"] = []string{"green", "drifted", "green", "drifted", "green", "drifted", "green", "drifted"}
	})
	bind(`a candidate that drifts once after an implementer round`, func(w *world, _ []string) {
		w.data["inputs"] = []string{"green", "drifted", "green", "landed"}
	})
	bind(`the cycle runs`, func(w *world, _ []string) {
		w.cycle(&steps{inputs: w.data["inputs"].([]string)})
	})
	bind(`the calls are "(.*)"`, func(w *world, a []string) {
		w.equal("calls", strings.Join(w.data["steps"].(*steps).calls, ","), a[0])
	})
	bind(`the feedback is returned and nothing landed`, func(w *world, _ []string) {
		w.ok(w.err)
		w.equal("feedback", w.data["feedback"], "fix it")
		w.equal("landed", w.data["landed"], false)
	})
	bind(`the cycle fails after (\d+) commits and (\d+) verifications`, func(w *world, a []string) {
		if w.err == nil {
			w.t.Fatal("the cycle did not fail")
		}
		calls := strings.Join(w.data["steps"].(*steps).calls, ",")
		w.equal("commits", strconv.Itoa(strings.Count(calls, "commit")), a[0])
		w.equal("verifications", strconv.Itoa(strings.Count(calls, "verify")), a[1])
	})
	bind(`the verifications were builder passes "(.*)"`, func(w *world, a []string) {
		w.equal("builder passes", strings.Join(w.data["steps"].(*steps).passes, ","), a[0])
	})
	bind(`a context that is cancelled during each step in turn`, func(*world, []string) {})
	bind(`the cycle and each resume run`, func(w *world, _ []string) {
		var late []string
		for _, entry := range []string{"cycle", "commit_failed", "review_only", "review", "review_fresh"} {
			for at := 0; at <= 3; at++ {
				ctx, cancel := context.WithCancel(context.Background())
				s := &steps{cancel: cancel, cancelAt: at}
				if at == 0 {
					cancel()
				}
				w.data["ctx"] = ctx
				_, landed, err := w.route(s, entry)
				full := map[string]int{"cycle": 3, "commit_failed": 2, "review_only": 3, "review": 2, "review_fresh": 3}[entry]
				if at < full && (len(s.calls) != at || !errors.Is(err, context.Canceled) || landed) {
					late = append(late, entry+" cancelled at "+strconv.Itoa(at)+" made "+strings.Join(s.calls, ","))
				}
				cancel()
			}
		}
		w.data["late"] = late
	})
	bind(`no call follows the cancelled one`, func(w *world, _ []string) {
		w.equal("late calls", strings.Join(w.data["late"].([]string), "; "), "")
	})
	bind(`a checkpoint stage "(.*)"`, func(w *world, a []string) { w.data["stage"] = a[0] })
	bind(`the Build resumes`, func(w *world, _ []string) {
		s := &steps{}
		w.data["steps"] = s
		w.err = route.Resume[int, string](context.Background(), s, w.data["stage"].(string))
	})
	bind(`the resume fails naming the stage and makes no call`, func(w *world, _ []string) {
		if w.err == nil || !strings.Contains(w.err.Error(), w.data["stage"].(string)) {
			w.t.Fatalf("got %v", w.err)
		}
		w.equal("calls", len(w.data["steps"].(*steps).calls), 0)
	})
}
