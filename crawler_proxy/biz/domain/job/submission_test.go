package job

import (
	"errors"
	"strings"
	"testing"
)

func TestSubmission(t *testing.T) {
	const id = "7704183921949315514"
	j := Job{OwnerID: "owner", CredentialID: "AAAA0000-0000-4000-8000-000000000001", Platform: "dy", Operation: "detail", RequestKey: "run.01_a-b", Params: Params{URLs: []string{id}}, ID: "spoof", Status: "succeeded", Partial: true}
	canonical, err := Submission(j)
	if err != nil || canonical.ID != "" || canonical.Partial || canonical.Status != "" || canonical.Params.MaxItems != 20 || canonical.CredentialID != strings.ToLower(j.CredentialID) {
		t.Fatalf("canonical submission: %+v %v", canonical, err)
	}
	j.Params.MaxItems = 20
	if again, err := Submission(j); err != nil || !canonical.SameIntent(again) {
		t.Fatal("defaults are not stable", again, err)
	}
	j.Params.URLs[0] = "https://www.douyin.com/video/" + id
	if err := ValidateSubmission(j); err != nil || canonical.Params.URLs[0] != id {
		t.Fatal("official URL or isolation", err)
	}
	for _, target := range []string{"", "1", strings.Repeat("7", 26), "https://other.invalid/video/" + id, "https://www.douyin.com/video/" + id + "?token=synthetic", "https://user@www.douyin.com/video/" + id, "https://v.douyin.com/redirect/"} {
		j.Params.URLs[0] = target
		if !errors.Is(ValidateSubmission(j), ErrInvalidSubmission) {
			t.Errorf("accepted %q", target)
		}
	}
	for _, key := range []string{"", "bad key", "key/1", strings.Repeat("x", 129)} {
		if ValidRequestKey(key) {
			t.Errorf("accepted key %q", key)
		}
	}
	for _, change := range []func(*Job){
		func(j *Job) { j.OwnerID = "" },
		func(j *Job) { j.CredentialID = "" },
		func(j *Job) { j.Platform = "xhs" },
		func(j *Job) { j.Operation = "search" },
		func(j *Job) { j.Params.Comments = true },
		func(j *Job) { j.Params.MaxItems = 101 },
		func(j *Job) { j.Params.Keywords = "k" },
		func(j *Job) { j.Params.URLs = []string{id, id} },
	} {
		bad := canonical
		change(&bad)
		if _, err := Submission(bad); !errors.Is(err, ErrInvalidSubmission) {
			t.Errorf("accepted invalid submission %+v", bad)
		}
	}
}
