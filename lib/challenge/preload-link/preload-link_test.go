//go:build go1.25

package preload_link

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"git.gammaspectra.live/git/go-away/lib/challenge"
	"git.gammaspectra.live/git/go-away/lib/policy"
)

type testState struct{ challenge.StateInterface }

func (testState) Settings() policy.StateSettings    { return policy.StateSettings{} }
func (testState) GetChallenges() challenge.Register { return nil }
func (testState) PrivateKeyFingerprint() []byte     { return nil }

type preloadResponse struct {
	*httptest.ResponseRecorder
	link string
}

func (response *preloadResponse) WriteHeader(status int) {
	if status == http.StatusEarlyHints {
		response.link = response.Header().Get("Link")
	}
	response.ResponseRecorder.WriteHeader(status)
}

func TestConcurrentPreloads(test *testing.T) {
	synctest.Test(test, func(test *testing.T) {
		state := testState{}
		preload := newPreload(test, state)
		responses := [2]*preloadResponse{
			{ResponseRecorder: httptest.NewRecorder()},
			{ResponseRecorder: httptest.NewRecorder()},
		}

		var requests sync.WaitGroup
		for _, response := range responses {
			requests.Go(func() { issuePreload(test, state, preload, response) })
		}

		// Verify only after both waiters have registered.
		synctest.Wait()

		for _, response := range responses {
			verifyPreload(state, preload, response.link)
		}
		requests.Wait()
	})
}

func newPreload(test *testing.T, state testState) *challenge.Registration {
	test.Helper()
	preload := &challenge.Registration{Name: Key, Path: "/preload", Duration: time.Hour}
	if err := FillRegistration(state, preload, nil); err != nil {
		test.Fatal(err)
	}
	return preload
}

func issuePreload(test *testing.T, state testState, preload *challenge.Registration, response http.ResponseWriter) {
	request, data := challenge.CreateRequestData(httptest.NewRequest("GET", "/", nil), state)
	request.ProtoMajor = 2
	expiry := data.Expiration(preload.Duration)
	key := challenge.GetChallengeKeyForRequest(state, preload, expiry, request)
	if result := preload.IssueChallenge(response, request, key, expiry); !result.Ok() {
		test.Errorf("preload failed: %v", result)
	}
}

func verifyPreload(state testState, preload *challenge.Registration, link string) {
	link, _, _ = strings.Cut(link, ">")
	request, _ := challenge.CreateRequestData(httptest.NewRequest("GET", strings.TrimPrefix(link, "<"), nil), state)
	preload.Handler.ServeHTTP(httptest.NewRecorder(), request)
}
