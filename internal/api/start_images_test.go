package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/backup"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func takesUploads(caps *terminalproto.Capabilities) { caps.Uploads = true }

// anImage is a PNG by its first bytes, with what it shows after them.
func anImage(shows string) []byte { return append([]byte("\x89PNG\r\n\x1a\n"), shows...) }

// sentImage is an image that reached a machine, and the path the machine gave it, which wants quoting in a prompt.
type sentImage struct{ Agent, Shows, Path string }

type sentImages struct {
	mu     sync.Mutex
	all    []sentImage
	refuse terminalproto.UploadCode // what the machines answer in place of keeping one
	before func(n int)              // called before image n is answered, counted from 1
}

func (s *sentImages) sent() []sentImage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.all)
}

func (s *sentImages) answers(refuse terminalproto.UploadCode, before func(int)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse, s.before = refuse, before
}

// takesImages has the machines of f take images from now on.
func (f *browseAPI) takesImages(t *testing.T) *sentImages {
	t.Helper()
	s := &sentImages{}
	data := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, hello, err := c.Read(ctx)
		if err != nil {
			return
		}
		if h, err := terminalproto.DecodeStreamHello(hello); err == nil {
			_ = f.srv.s.terminals.Bind(r.Context(), f.uid, strings.TrimPrefix(r.URL.Path, "/"), h, c)
		}
	}))
	t.Cleanup(data.Close)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upload = func(agent string, m terminalproto.Message, in terminalproto.Upload) terminalproto.Body {
		if !in.Launch {
			t.Error("an image was sent to a session")
		}
		go serveUpload(data.URL+"/"+agent, m, in, func(image []byte) terminalproto.UploadResult {
			s.mu.Lock()
			n := len(s.all) + 1
			got := sentImage{agent, strings.TrimPrefix(string(image), string(anImage(""))), fmt.Sprintf("/home/tester/launch uploads/img-%d.png", n)}
			s.all = append(s.all, got)
			refuse, before := s.refuse, s.before
			s.mu.Unlock()
			if before != nil {
				before(n)
			}
			if refuse != "" {
				return terminalproto.UploadResult{Code: refuse}
			}
			return terminalproto.UploadResult{Code: terminalproto.UploadOK, Path: got.Path}
		})
		return terminalproto.Result{Code: terminalproto.OK}
	}
	return s
}

// waitSent waits until n images have reached a machine.
func (s *sentImages) waitSent(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(s.sent()) < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d images reached a machine", len(s.sent()), n)
		}
	}
}

// putImage sends image n of start id as its page does, with whatever stands for n.
func (f *launchAPI) putImage(t *testing.T, cookie, id, n string, image []byte, mime string) (int, map[string]any, string) {
	t.Helper()
	return f.putImageFrom(t, "https://reet.example", cookie, id, n, image, mime)
}

// putImageFrom is putImage from a page of origin, with no such header or no cookie where that is empty.
func (f *launchAPI) putImageFrom(t *testing.T, origin, cookie, id, n string, image []byte, mime string) (int, map[string]any, string) {
	t.Helper()
	r := httptest.NewRequest("PUT", startsPath+"/"+id+"/images/"+n, bytes.NewReader(image))
	r.Header.Set("Content-Type", mime)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

// getImage reads image n of start id back.
func (f *launchAPI) getImage(t *testing.T, cookie, id, n string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", startsPath+"/"+id+"/images/"+n, nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w
}

// attached sends images that show these for a start that is still to be posted, and returns its request id.
func (f *launchAPI) attached(t *testing.T, shows ...string) string {
	t.Helper()
	id := cloneID()
	for n, shown := range shows {
		if code, _, raw := f.putImage(t, f.cookie, id, strconv.Itoa(n), anImage(shown), "image/png"); code != http.StatusNoContent || raw != "" {
			t.Fatalf("image %d: %d %s", n, code, raw)
		}
	}
	return id
}

// posts posts start id with the number of images it names.
func (f *launchAPI) posts(t *testing.T, id, agent string, images int, extra map[string]any) (int, map[string]any, string) {
	t.Helper()
	body := launchBody(agent, id, extra)
	body["images"] = images
	return f.do(t, f.cookie, "POST", startsPath, body)
}

// startsWith posts a start whose images show these, which must be taken, and returns its request id.
func (f *launchAPI) startsWith(t *testing.T, agent string, extra map[string]any, shows ...string) string {
	t.Helper()
	id := f.attached(t, shows...)
	if code, _, raw := f.posts(t, id, agent, len(shows), extra); code != http.StatusAccepted || strings.Contains(raw, `"images"`) {
		t.Fatal(code, raw)
	}
	return id
}

// imagesKept is every file under the images' folder, by its name there, with what it shows.
func (f *browseAPI) imagesKept(t *testing.T) map[string]string {
	t.Helper()
	kept, folder := map[string]string{}, filepath.Join(f.dir, "start-images")
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		files, err := os.ReadDir(filepath.Join(folder, e.Name()))
		if err != nil || len(files) == 0 {
			kept[e.Name()] = fmt.Sprint("no files: ", err)
		}
		for _, file := range files {
			data, err := os.ReadFile(filepath.Join(folder, e.Name(), file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			kept[e.Name()+"/"+file.Name()] = strings.TrimPrefix(string(data), string(anImage("")))
		}
	}
	return kept
}

// keeps checks that the images' folder holds what shows says of start id, by number, and nothing else.
func (f *browseAPI) keeps(t *testing.T, id string, shows ...string) {
	t.Helper()
	want := map[string]string{}
	for n, shown := range shows {
		want[fmt.Sprintf("%d-%s/%d", f.uid, id, n)] = shown
	}
	if kept := f.imagesKept(t); !reflect.DeepEqual(kept, want) {
		t.Fatalf("kept %v, not %v", kept, want)
	}
}

// keepsNone waits for the last run to end, which deletes its images as it does, and checks that none are left.
func (f *browseAPI) keepsNone(t *testing.T) {
	t.Helper()
	f.srv.s.sessionStarts.active.Wait()
	if kept := f.imagesKept(t); len(kept) != 0 {
		t.Fatalf("still kept: %v", kept)
	}
}

// onStudio asks for Claude in a folder of studio, which is there.
func onStudio() map[string]any {
	return map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
}

func TestAStartsImagesReachItsPromptAndAreDeleted(t *testing.T) {
	t.Run("in a VM made for it", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
		there, b := f.takesImages(t), f.browser()
		logs := captureLog(t)
		ask := inVM()
		ask["title"] = ""
		id := b.startsWith(t, f.agent, ask, "a zebra", "a quokka")
		got := b.startEnds(t, id)
		vm := f.onlyVM(t)
		first, second := "/home/tester/launch uploads/img-1.png", "/home/tester/launch uploads/img-2.png"
		if sent := there.sent(); !reflect.DeepEqual(sent, []sentImage{{vm.ID, "a zebra", first}, {vm.ID, "a quokka", second}}) {
			t.Fatalf("the VM was sent %+v, the start %+v", sent, got)
		}
		creates := f.createsSent()
		if got.State != "started" || len(creates) != 1 || creates[0].Prompt != launchTestPrompt+"\n\nImages: '"+first+"' '"+second+"'" {
			t.Fatalf("the start %+v, asked for %+v", got, creates)
		}
		title, origin := terminalproto.ResolveTitle("", "", "claude", launchTestPrompt, creates[0].Dir)
		if creates[0].Title != title || creates[0].TitleOrigin != origin || got.Title != title || got.Session.Title != title {
			t.Errorf("it is called %q (%s), the start %q and its session %q, not %q", creates[0].Title, creates[0].TitleOrigin, got.Title, got.Session.Title, title)
		}
		if got.Launch.Prompt != launchTestPrompt {
			t.Errorf("it holds the prompt %q", got.Launch.Prompt)
		}
		f.keepsNone(t)
		if _, _, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); strings.Contains(raw, `"images"`) {
			t.Errorf("it still names images: %s", raw)
		}
		if w := b.getImage(t, b.cookie, id, "0"); w.Code != http.StatusNotFound {
			t.Errorf("a deleted image: %d %s", w.Code, w.Body)
		}
		events := uploadEvents(t, f.st, f.uid)
		if len(events) != 2 {
			t.Fatalf("the record of them: %+v", events)
		}
		for _, e := range events {
			var detail map[string]string
			if err := json.Unmarshal([]byte(e.Detail), &detail); err != nil || !reflect.DeepEqual(detail, map[string]string{"machine": vm.ID, "host": vm.Host, "launch": "true", "mime": "image/png", "size": "<256 KiB"}) {
				t.Errorf("the record of one: %s %v", e.Detail, err)
			}
		}
		for _, secret := range []string{"zebra", "quokka", "img-1", "flaky login"} {
			if strings.Contains(logs.String(), secret) {
				t.Errorf("%q was logged", secret)
			}
		}
	})
	// The images are most of what some prompts say. An agent's own command takes no single word, and images make it more.
	for name, c := range map[string][2]string{"one word": {"Fix", "Fix\n\n"}, "no words": {"", ""}} {
		t.Run("with "+name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady, guest: func(caps *terminalproto.Capabilities) { takesUploads(caps); takesYOLO(caps) }})
			there, b := f.takesImages(t), f.browser()
			b.allowYOLO(t)
			for _, ask := range []map[string]any{inVM(), onStudio()} {
				agent := f.agent
				if ask["where"] == "machine" {
					agent = f.onlyVM(t).ID
				}
				ask["prompt"], ask["yolo"] = c[0], true
				got := b.startEnds(t, b.startsWith(t, agent, ask, "a zebra"))
				creates, sent := f.createsSent(), there.sent()
				if got.State != "started" || creates[len(creates)-1].Prompt != c[1]+"Image: '"+sent[len(sent)-1].Path+"'" {
					t.Fatalf("the start %+v, asked for %+v", got, creates)
				}
			}
			f.keepsNone(t)
		})
	}
	t.Run("on the machine itself, with its paths past the prompt's limit", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		there, b := f.takesImages(t), f.browser()
		ask := onStudio()
		ask["prompt"] = "hello " + strings.Repeat("x", terminalproto.MaxPromptBytes-30)
		id := b.startsWith(t, f.agent, ask, "a zebra")
		got := b.fails(t, id, "prompt_too_long")
		if len(there.sent()) != 1 || len(f.createsSent()) != 0 || strings.Contains(got.Sentence, "img-") {
			t.Fatalf("the start %+v, asked for %+v", got, f.createsSent())
		}
		f.keeps(t, id, "a zebra")
	})
}

func TestImagesGoWithTheirStart(t *testing.T) {
	// failed is a start with an image that failed, on studio itself.
	failed := func(t *testing.T) (*browseAPI, string) {
		t.Helper()
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		f.creating(refusesTheLaunch)
		id := f.browser().startsWith(t, f.agent, onStudio(), "a zebra")
		f.browser().fails(t, id, "folder_unavailable")
		f.keeps(t, id, "a zebra")
		return f, id
	}
	t.Run("stopped while its VM is made", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		id := f.browser().startsWith(t, f.agent, inVM(), "a zebra")
		f.waitHeld(t, 1)
		f.keeps(t, id, "a zebra")
		f.browser().stopBegins(t, id)
		f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, repoCloneCaps())
		f.release(t, terminalproto.VMMakeResult{})
		f.stoppedWithNothingLeft(t, id, "machine stopped, code waiting, skills waiting, agent waiting")
		f.keepsNone(t)
	})
	// travels has the first image of a start held on its way, which can still be stopped, and lets it go on.
	travels := func(t *testing.T, f *browseAPI, refuse terminalproto.UploadCode) (there *sentImages, arrives func()) {
		t.Helper()
		arrive := make(chan struct{})
		arrives = sync.OnceFunc(func() { close(arrive) })
		t.Cleanup(arrives)
		there = f.takesImages(t)
		there.answers(refuse, func(int) { <-arrive })
		return there, arrives
	}
	for name, refuse := range map[string]terminalproto.UploadCode{"stopped while they go to its VM": "", "stopped, and then its VM refused one": terminalproto.UploadFailed} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
			there, arrives := travels(t, f, refuse)
			id := f.browser().startsWith(t, f.agent, inVM(), "a zebra", "a quokka")
			there.waitSent(t, 1)
			f.browser().stopBegins(t, id)
			arrives()
			f.stoppedWithNothingLeft(t, id, "machine done, code done, skills done, agent stopped")
			if sent := there.sent(); len(sent) != 1 {
				t.Errorf("a stopped start sent %+v", sent)
			}
			f.keepsNone(t)
		})
	}
	t.Run("stopped while they go to studio", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		there, arrives := travels(t, f, "")
		id := f.browser().startsWith(t, f.agent, onStudio(), "a zebra", "a quokka")
		there.waitSent(t, 1)
		if status, view, raw := f.browser().stop(t, id); status != http.StatusOK || view.State != "stopped" {
			t.Fatal(status, raw)
		}
		if kept := f.imagesKept(t); len(kept) != 0 { // at once, and not when its runner notices
			t.Fatalf("still kept: %v", kept)
		}
		arrives()
		f.keepsNone(t)
		if sent := there.sent(); len(sent) != 1 || len(f.createsSent()) != 0 {
			t.Errorf("a stopped start sent %+v and asked for %+v", sent, f.createsSent())
		}
		// It has none any more, but says how many it was given, to whoever reads it whole.
		if got := f.browser().startEnds(t, id); got.State != "stopped" || got.Code != "" || got.Images != nil || got.AskedImages != 2 {
			t.Errorf("the start: %+v", got)
		}
	})
	t.Run("dismissed", func(t *testing.T) {
		f, id := failed(t)
		f.browser().dismissed(t, id)
		f.keepsNone(t)
	})
	t.Run("a day after it failed", func(t *testing.T) {
		f, id := failed(t)
		later := time.Now().Add(23 * time.Hour)
		f.srv.s.sessionStarts.sweep(later)
		f.keeps(t, id, "a zebra")
		f.srv.s.sessionStarts.sweep(later.Add(2 * time.Hour))
		f.keepsNone(t)
	})
	t.Run("the fifty-first to have ended", func(t *testing.T) {
		f, id := failed(t)
		r := &f.srv.s.sessionStarts
		for i := range maxStartsEnded {
			f.keeps(t, id, "a zebra")
			key := startKey(f.uid, strconv.Itoa(i))
			if _, fresh, err := r.add(key, heldStart{in: sessionStartInput{By: "browser"}, phase: startStarting}); !fresh || err != nil {
				t.Fatal(fresh, err)
			}
			r.active.Done()
			r.update(key, func(h *heldStart) { h.phase = startFailed })
		}
		f.keepsNone(t)
	})
	t.Run("when no start took them within the hour", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		id, r := f.browser().attached(t, "a zebra"), &f.srv.s.sessionStarts
		r.sweep(time.Now().Add(59 * time.Minute))
		f.keeps(t, id, "a zebra")
		// A start that is posted at the last moment still finds them once it is held.
		key := startKey(f.uid, id)
		set := r.images.sets[key]
		set.at = time.Now().Add(-61 * time.Minute)
		r.images.sets[key] = set
		if !r.images.arrived(key, 1) {
			t.Fatal("they did not arrive")
		}
		r.sweep(time.Now())
		f.keeps(t, id, "a zebra")
		r.sweep(time.Now().Add(61 * time.Minute))
		f.keepsNone(t)
	})
	t.Run("when the server closes", func(t *testing.T) {
		f, _ := failed(t)
		f.browser().attached(t, "a quokka")
		_ = f.srv.Close()
		f.keepsNone(t)
		if code, out, raw := f.browser().putImage(t, f.cookie, cloneID(), "0", anImage(""), "image/png"); code != http.StatusInternalServerError || out["code"] != "images_unkept" {
			t.Fatal(code, raw)
		}
	})
}

// A server that closes while images travel does not wait for them, and the start says why it failed.
func TestAServerThatClosesWhileImagesTravel(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesUploads})
	there, never := f.takesImages(t), make(chan struct{})
	t.Cleanup(func() { close(never) })
	there.answers("", func(int) { <-never })
	id := f.browser().startsWith(t, f.agent, onStudio(), "a zebra")
	there.waitSent(t, 1)
	done := make(chan struct{})
	go func() { _ = f.srv.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited for an image")
	}
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != startFailed || h.failure.Sentence != sentenceShuttingDown || len(f.createsSent()) != 0 {
		t.Fatalf("the start: %+v, asked for %+v", h, f.createsSent())
	}
	f.keepsNone(t)
}

func TestImagesSurviveAFailureForTheRetry(t *testing.T) {
	t.Run("in the VM that is there", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
		there, b := f.takesImages(t), f.browser()
		f.creating(refusesTheLaunch)
		id := b.startsWith(t, f.agent, inVM(), "a zebra", "a quokka")
		got := b.fails(t, id, "folder_unavailable")
		if !reflect.DeepEqual(got.Images, []startImage{{"image/png", len(anImage("a zebra"))}, {"image/png", len(anImage("a quokka"))}}) {
			t.Fatalf("its images: %+v", got.Images)
		}
		if _, _, raw := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", ""); !strings.Contains(raw, id) || strings.Contains(raw, `"images"`) || strings.Contains(raw, `"askedImages"`) {
			t.Errorf("the listing: %s", raw)
		}
		if w := b.getImage(t, b.cookie, id, "1"); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), anImage("a quokka")) {
			t.Errorf("read back: %d %q", w.Code, w.Body)
		}
		first := id
		id = b.triedAgain(t, id, "")
		if got := b.fails(t, id, "folder_unavailable"); len(got.Images) != 2 || got.AskedImages != 2 {
			t.Fatalf("the start: %+v", got)
		}
		f.keeps(t, id, "a zebra", "a quokka")
		if w := b.getImage(t, b.cookie, first, "0"); w.Code != http.StatusNotFound {
			t.Errorf("the start it took the place of has them too: %d", w.Code)
		}
		f.creating(nil)
		id = b.triedAgain(t, id, "")
		b.starts(t, id, f.onlyVM(t).ID)
		f.keepsNone(t)
		sent, creates := there.sent(), f.createsSent()
		if len(sent) != 6 || len(creates) != 3 || creates[2].Prompt != launchTestPrompt+"\n\nImages: '"+sent[4].Path+"' '"+sent[5].Path+"'" || sent[4].Shows != "a zebra" || sent[5].Shows != "a quokka" {
			t.Fatalf("sent %+v, asked for %+v", sent, creates)
		}
	})
	t.Run("with the folder copied", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: copying, guest: takesUploads, clone: func() terminalproto.Body {
			return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNoAccess}
		}})
		there, b := f.takesImages(t), f.browser()
		id := b.startsWith(t, f.agent, map[string]any{"where": "vm", "projectId": f.savedLike(t, "acme/site").ID, "tool": "claude", "prompt": launchTestPrompt}, "a zebra")
		b.fails(t, id, "no_access")
		id = b.triedAgain(t, id, "folder")
		if got := b.startEnds(t, id); got.State != "started" || len(there.sent()) != 1 || !strings.HasSuffix(f.createsSent()[0].Prompt, "\n\nImage: '"+there.sent()[0].Path+"'") {
			t.Fatalf("the start %+v, sent %+v, asked for %+v", got, there.sent(), f.createsSent())
		}
		f.keepsNone(t)
	})
	// Its page may have sent some under the retry's id too: the start it tries again is what says which it has.
	t.Run("and only its own", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		b := f.browser()
		f.creating(refusesTheLaunch)
		for _, shows := range [][]string{{"a zebra"}, nil} {
			id, next := b.startsWith(t, f.agent, onStudio(), shows...), b.attached(t, "a quokka", "a numbat")
			b.fails(t, id, "folder_unavailable")
			if status, _, raw := b.again(t, id, next, ""); status != http.StatusAccepted {
				t.Fatal(status, raw)
			}
			b.fails(t, next, "folder_unavailable")
			f.keeps(t, next, shows...)
			b.dismissed(t, next)
		}
	})
	t.Run("once an image did not reach the machine", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		there, b := f.takesImages(t), f.browser()
		there.answers(terminalproto.UploadQuota, nil)
		id := b.startsWith(t, f.agent, onStudio(), "a zebra", "a quokka")
		got := b.fails(t, id, "upload_quota")
		if got.Sentence != "That session has no room for more images." || got.Uncertain || len(there.sent()) != 1 || len(f.createsSent()) != 0 {
			t.Fatalf("the start %+v, sent %+v, asked for %+v", got, there.sent(), f.createsSent())
		}
		if steps := strings.TrimSuffix(stepsOf(got), " timed"); steps != "machine done, code done, agent failed" {
			t.Errorf("its steps: %s", steps)
		}
		if events := uploadEvents(t, f.st, f.uid); len(events) != 0 {
			t.Errorf("the record of one that was not kept: %+v", events)
		}
		f.keeps(t, id, "a zebra", "a quokka")
		there.answers("", nil)
		b.starts(t, b.triedAgain(t, id, ""), f.agent)
		f.keepsNone(t)
	})
	t.Run("once the machine refused the whole request", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.mu.Lock()
		f.upload = func(string, terminalproto.Message, terminalproto.Upload) terminalproto.Body {
			return terminalproto.Result{Code: terminalproto.Denied}
		}
		f.mu.Unlock()
		b := f.browser()
		id := b.startsWith(t, f.agent, onStudio(), "a zebra")
		if got := b.fails(t, id, "machine_refused"); got.Sentence != "That machine refused to start the agent. Check the machine, then try again." {
			t.Fatalf("the start: %+v", got)
		}
		f.keeps(t, id, "a zebra")
	})
	t.Run("and a retry that is refused", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
		f.takesImages(t)
		b := f.browser()
		f.creating(refusesTheLaunch)
		id := b.startsWith(t, f.agent, inVM(), "a zebra")
		b.fails(t, id, "folder_unavailable")
		off := repoCloneCaps()
		off.UploadsOff = true
		f.connect(t, f.onlyVM(t).ID, off)
		next := cloneID()
		if status, view, raw := b.again(t, id, next, ""); status != http.StatusConflict || view.Code != "uploads_off" || view.Sentence != "Image uploads are off on this machine." || f.srv.s.startKnown(f.uid, next) {
			t.Fatal(status, raw)
		}
		b.fails(t, id, "folder_unavailable")
		f.keeps(t, id, "a zebra")
	})
}

// A create that may have made an agent is sent again as it was, so nothing is uploaded for it. Its images are kept until
// it is known: they are wanted again if no agent runs.
func TestAnUncertainStartKeepsItsImages(t *testing.T) {
	lost := func(t *testing.T) (*browseAPI, *sentImages, string) {
		t.Helper()
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		there := f.takesImages(t)
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		id := f.browser().startsWith(t, f.agent, onStudio(), "a zebra")
		f.waitCreates(t, 1)
		f.peers[f.agent].Close()
		if got := f.browser().neverHears(t, id); len(got.Images) != 1 {
			t.Fatalf("the start: %+v", got)
		}
		f.keeps(t, id, "a zebra")
		f.creating(nil)
		return f, there, id
	}
	back := func(t *testing.T, f *browseAPI) {
		t.Helper()
		caps := repoCloneCaps()
		caps.Uploads = true
		f.connect(t, f.agent, caps)
	}
	t.Run("which had its agent", func(t *testing.T) {
		f, there, id := lost(t)
		f.reports(t, terminalproto.Running)
		back(t, f)
		b := f.browser()
		id = b.triedAgain(t, id, "")
		b.starts(t, id, f.agent) // Another prompt under the create's own id would be a conflict.
		if len(there.sent()) != 1 || len(f.createsSent()) != 1 {
			t.Fatalf("sent %+v, asked for %+v", there.sent(), f.createsSent())
		}
		f.keepsNone(t)
	})
	t.Run("which had none", func(t *testing.T) {
		f, there, id := lost(t)
		f.reports(t, "")
		back(t, f)
		b := f.browser()
		id = b.triedAgain(t, id, "")
		if got := b.fails(t, id, ""); got.Uncertain || len(got.Images) != 1 || len(there.sent()) != 1 {
			t.Fatalf("the start: %+v, sent %+v", got, there.sent())
		}
		b.starts(t, b.triedAgain(t, id, ""), f.agent)
		creates, sent := f.createsSent(), there.sent()
		if len(sent) != 2 || len(creates) != 2 || creates[1].Prompt != launchTestPrompt+"\n\nImage: '"+sent[1].Path+"'" {
			t.Fatalf("sent %+v, asked for %+v", sent, creates)
		}
		f.keepsNone(t)
	})
}

func TestAStartNamingAMissingImageIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); takesUploads(caps) }})
	there, b := f.takesImages(t), f.browser()
	refused := func(name, id string, images int, extra map[string]any, status int, answer string) {
		t.Helper()
		if code, _, raw := b.posts(t, id, f.agent, images, extra); code != status || raw != answer {
			t.Errorf("%s: %d %s", name, code, raw)
		}
		if reserved, err := f.st.SessionStartReservedFor(f.uid, id); reserved || err != nil || f.srv.s.startKnown(f.uid, id) {
			t.Errorf("%s: the refused start is held (%v)", name, err)
		}
	}
	const missing = `{"code":"images_missing","error":"Not every image arrived. Attach them again.","message":"Not every image arrived. Attach them again."}`
	refused("none came", cloneID(), 1, onStudio(), 409, missing)
	one := b.attached(t, "a zebra")
	refused("one of two came", one, 2, onStudio(), 409, missing)
	if code, _, raw := b.putImage(t, b.cookie, one, "2", anImage("a numbat"), "image/png"); code != http.StatusNoContent {
		t.Fatal(code, raw)
	}
	refused("the middle one is missing", one, 3, onStudio(), 409, missing)
	refused("two came, and not the first two", one, 2, onStudio(), 409, missing)
	refused("fewer than none", one, -1, onStudio(), 400, invalidStart)
	refused("more than twenty", one, 21, onStudio(), 400, invalidStart)
	shell := map[string]any{"where": "machine", "dir": "/home/tester/site"}
	refused("a terminal", one, 1, shell, 400, invalidStart)
	refused("a terminal in a VM", one, 1, map[string]any{"where": "vm", "empty": true}, 400, invalidStart)
	if len(f.sentRequests()) != 0 || len(there.sent()) != 0 {
		t.Fatalf("a machine was asked %+v", f.sentRequests())
	}
	// It can be posted again once the rest is there, and what it does not name goes.
	if code, _, raw := b.putImage(t, b.cookie, one, "1", anImage("a quokka"), "image/png"); code != http.StatusNoContent {
		t.Fatal(code, raw)
	}
	f.creating(refusesTheLaunch)
	if code, _, raw := b.posts(t, one, f.agent, 2, onStudio()); code != http.StatusAccepted {
		t.Fatal(code, raw)
	}
	f.keeps(t, one, "a zebra", "a quokka")
	if got := b.fails(t, one, "folder_unavailable"); len(got.Images) != 2 {
		t.Fatalf("the start: %+v", got)
	}
	// A start that is held has its images, and answers whatever became of them.
	taken := func(id string) {
		t.Helper()
		if code, out, raw := b.putImage(t, b.cookie, id, "0", anImage("another"), "image/png"); code != http.StatusConflict || out["code"] != "images_taken" || out["error"] != "This start has its images already." {
			t.Fatal(code, raw)
		}
	}
	taken(one)
	f.creating(nil)
	started := b.triedAgain(t, one, "")
	b.starts(t, started, f.agent)
	f.keepsNone(t)
	taken(started)
	f.keepsNone(t)
	if code, _, raw := b.posts(t, started, f.agent, 2, onStudio()); code != http.StatusOK {
		t.Fatal(code, raw)
	}
	// Nor does one that reet let go of, as nothing could ever take them.
	b.dismissed(t, started)
	if code, out, raw := b.putImage(t, b.cookie, started, "0", anImage("another"), "image/png"); code != http.StatusConflict || out["code"] != "start_restarted" {
		t.Fatal(code, raw)
	}
	f.keepsNone(t)
	none := b.attached(t, "a zebra")
	if code, _, raw := b.posts(t, none, f.agent, 0, onStudio()); code != http.StatusAccepted {
		t.Fatal(code, raw)
	}
	f.keepsNone(t)
	if creates := f.createsSent(); creates[len(creates)-1].Prompt != launchTestPrompt {
		t.Fatalf("a start that names no image asked for %+v", creates)
	}
}

// What a machine that is there says of images is known at the press, in the words of the upload route. A VM that has
// still to be made or woken says it once it is there.
func TestAMachineThatTakesNoImagesIsSaidSo(t *testing.T) {
	for name, change := range map[string]func(*terminalproto.Capabilities){
		"upload_unsupported": func(*terminalproto.Capabilities) {},
		"uploads_off":        func(caps *terminalproto.Capabilities) { caps.UploadsOff = true },
		"machine_locked": func(caps *terminalproto.Capabilities) { // which reports nothing else
			*caps = terminalproto.Capabilities{ProtocolVersion: terminalproto.Version, OS: "linux", OSUser: "dev", HealthEnabled: true, Readiness: terminalproto.DisabledLocally, Locked: true}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: change})
			b := f.browser()
			up := &uploadAPIFixture{srv: f.srv}
			code, out, answer := up.post(t, f.cookie, "/api/v2/machines/"+f.agent+"/uploads", anImage(""), "image/png", "https://reet.example")
			if code != http.StatusConflict || out["code"] != name {
				t.Fatal(code, answer)
			}
			id := b.attached(t, "a zebra")
			for _, ask := range []map[string]any{onStudio(), {"where": "machine", "repo": "acme/site", "tool": "claude"}} {
				if status, _, raw := b.posts(t, id, f.agent, 1, ask); status != code || raw != answer {
					t.Fatalf("%v: %d %s\nwant %d %s", ask, status, raw, code, answer)
				}
			}
			if f.srv.s.startKnown(f.uid, id) || len(f.sentRequests()) != 0 {
				t.Fatalf("it is held, or a machine was asked %+v", f.sentRequests())
			}
			f.keeps(t, id, "a zebra") // to be posted again once that is put right
		})
	}
	t.Run("a VM made for it", func(t *testing.T) {
		// studio's own uploads are no matter to its VM.
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); caps.UploadsOff = true }})
		b := f.browser()
		id := b.startsWith(t, f.agent, inVM(), "a zebra")
		got := b.fails(t, id, "upload_unsupported")
		steps := strings.ReplaceAll(stepsOf(got), " timed", "") // a step that took less than a millisecond has no time
		if got.Sentence != "Update reet on that machine to attach images." || len(f.createsSent()) != 0 || steps != "machine done, code done, skills done, agent failed" {
			t.Fatalf("the start %+v, its steps %s", got, steps)
		}
	})
	t.Run("a VM that is asleep", func(t *testing.T) {
		quickLooks(t)
		f, vm, _ := keptVM(t, vmAgainCaps())
		there, b := f.takesImages(t), f.browser()
		f.answering(func(terminalproto.Body) terminalproto.Body {
			caps := cloneRemoveCaps()
			caps.Uploads = true
			f.connect(t, vm.ID, caps)
			return terminalproto.VMMakeResult{}
		})
		ask := onStudio()
		ask["dir"] = "/home/tester/app"
		b.starts(t, b.startsWith(t, vm.ID, ask, "a zebra"), vm.ID)
		if len(there.sent()) != 1 {
			t.Fatalf("sent %+v", there.sent())
		}
		f.keepsNone(t)
	})
}

// While images travel the machine and the code are there, and it is the agent that is waited for. So it stays for what the
// machine then does, as after a clone.
func TestImagesTravelInTheAgentsStep(t *testing.T) {
	type start func(t *testing.T) (f *browseAPI, agent string, ask map[string]any)
	studio := func(t *testing.T) (*browseAPI, string, map[string]any) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { takesUploads(caps); caps.RepoClone = true }})
		return f, f.agent, onStudio()
	}
	named := func(t *testing.T) (*browseAPI, string, map[string]any) {
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		vm, caps := f.addVM(t, f.agent, "vm-1"), repoCloneCaps()
		takesUploads(&caps)
		f.connect(t, vm.ID, caps)
		return f, vm.ID, onStudio()
	}
	isolated := func(in start) start {
		return func(t *testing.T) (*browseAPI, string, map[string]any) {
			f, agent, ask := in(t)
			ask["worktree"], ask["project"] = worktreeTestRun, worktreeTestProject
			return f, agent, ask
		}
	}
	for name, c := range map[string]struct {
		in       start
		worktree bool
		ready    string // the steps before the agent's
	}{
		"on the machine itself":              {studio, false, "machine done, code done"},
		"on the machine itself, a worktree":  {isolated(studio), true, "machine done, code done"},
		"in a VM its person named":           {named, false, "machine done, code done"},
		"in a VM its person named, worktree": {isolated(named), true, "machine done, code done"},
		"in a clone on the machine itself": {func(t *testing.T) (*browseAPI, string, map[string]any) {
			f, agent, _ := studio(t)
			return f, agent, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude", "prompt": launchTestPrompt}
		}, true, "machine done, code done"},
		"in a VM made for it": {func(t *testing.T) (*browseAPI, string, map[string]any) {
			f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
			return f, f.agent, inVM()
		}, true, "machine done, code done, skills done"},
		"in a VM made for it, a copy": {func(t *testing.T) (*browseAPI, string, map[string]any) {
			f := serverStarts(t, vmCloneHost{caps: copying, guest: takesUploads})
			return f, f.agent, map[string]any{"where": "vm", "from": "folder", "projectId": f.savedLike(t, "").ID, "tool": "claude", "prompt": launchTestPrompt}
		}, false, "machine done, code done, skills done"},
	} {
		t.Run(name, func(t *testing.T) {
			f, agent, ask := c.in(t)
			there, b, arrive := f.takesImages(t), f.browser(), make(chan struct{})
			arrives := sync.OnceFunc(func() { close(arrive) })
			t.Cleanup(arrives)
			there.answers("", func(int) { <-arrive })
			id := b.attached(t, "a zebra")
			f.creating(func(terminalproto.Create) terminalproto.Body {
				// The machine says each stage, and the start shows it before the next.
				stages := []terminalproto.LaunchStage{terminalproto.StageResolving, terminalproto.StageWorktree, terminalproto.StageStarting}
				if !c.worktree {
					stages = slices.Delete(stages, 1, 2)
				}
				peer := f.peers[there.sent()[0].Agent]
				for _, stage := range stages {
					if err := peer.Receive(terminalproto.Message{Version: terminalproto.Version, Generation: peer.Generation, RequestID: id, Body: &terminalproto.LaunchProgress{Stage: stage}}); err != nil {
						t.Error(err)
					}
					for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
						h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
						view := f.srv.s.startViewOf(f.uid, &h, false)
						if last := view.Steps[len(view.Steps)-1]; last.State == "running" && last.Stage == string(stage) {
							break
						}
						if time.Now().After(deadline) {
							t.Errorf("the agent's step never said %s: %+v", stage, view.Steps)
							break
						}
					}
				}
				return terminalproto.SessionChanged{State: terminalproto.Running}
			})
			if code, _, raw := b.posts(t, id, agent, 1, ask); code != http.StatusAccepted {
				t.Fatal(code, raw)
			}
			there.waitSent(t, 1)
			sent := time.Now().UnixMilli()
			_, _, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, "")
			var view startView
			if err := json.Unmarshal([]byte(raw), &view); err != nil {
				t.Fatal(raw, err)
			}
			if steps := strings.ReplaceAll(stepsOf(view), " timed", ""); steps != c.ready+", agent running" || !view.CanStop {
				t.Errorf("while its image travels: %s", steps)
			}
			time.Sleep(20 * time.Millisecond) // which is the agent's, and not the code's
			arrives()
			got := b.startEnds(t, id)
			if steps := strings.ReplaceAll(stepsOf(got), " timed", ""); got.State != "started" || steps != c.ready+", agent done" {
				t.Fatalf("the start: %+v", got)
			}
			if creates := f.createsSent(); len(creates) != 1 || (creates[0].Worktree != "") != c.worktree {
				t.Errorf("asked for %+v", creates)
			}
			for i, step := range got.Steps {
				if last := i == len(got.Steps)-1; !last && step.Ended > sent || last && (step.Began == 0 || step.Began > sent) {
					t.Errorf("the image reached the machine at %d: %+v", sent, step)
				}
			}
		})
	}
	// A stop, or whatever else ended it, may come just before.
	for _, phase := range []string{startStopping, startStopped, startFailed} {
		t.Run(phase+" as they were to go", func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: takesUploads})
			there, key := f.takesImages(t), startKey(f.uid, f.heldWith(t, phase, 20, func(h *heldStart) { h.marks = []stageMark{{"there", h.created}} }))
			before, _ := f.srv.s.sessionStarts.get(key)
			f.srv.s.sendImages(t.Context(), f.uid, key, &before, &terminalLaunch{AgentID: f.agent})
			if after, _ := f.srv.s.sessionStarts.get(key); after.phase != phase || !reflect.DeepEqual(after.marks, before.marks) || len(there.sent()) != 0 {
				t.Fatalf("it changed to %+v, sent %+v", after, there.sent())
			}
		})
	}
}

// They are sent once nothing is left to ask, and an answer that never comes sends none.
func TestImagesWaitForTheAnswer(t *testing.T) {
	t.Run("and its VM takes none", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		b := f.browser()
		id := b.startsWith(t, f.agent, inVM(), "a zebra")
		b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		got := b.fails(t, id, "upload_unsupported")
		if steps := strings.ReplaceAll(stepsOf(got), " timed", ""); steps != "machine done, code done, skills skipped, agent failed" {
			t.Errorf("its steps: %s", steps)
		}
		f.keeps(t, id, "a zebra")
	})
	f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
	there, b := f.takesImages(t), f.browser()
	b.allowYOLO(t)
	ask := inVM()
	ask["yolo"] = true
	id := b.startsWith(t, f.agent, ask, "a zebra")
	b.pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, skills done, agent paused")
	if sent := there.sent(); len(sent) != 0 {
		t.Fatalf("sent before the answer: %+v", sent)
	}
	f.keeps(t, id, "a zebra")
	if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	b.starts(t, id, f.onlyVM(t).ID)
	f.keepsNone(t)
	if creates := f.createsSent(); len(there.sent()) != 1 || len(creates) != 1 || creates[0].Yolo {
		t.Fatalf("sent %+v, asked for %+v", there.sent(), creates)
	}
}

// imageLimits lowers what the images of one start and those of an account may come to.
func imageLimits(t *testing.T, start, account int) {
	t.Helper()
	was, all := maxStartImageBytes, maxAccountImageBytes
	if was != 50<<20 || all != 200<<20 {
		t.Fatalf("a start may have %d bytes and an account %d", was, all)
	}
	maxStartImageBytes, maxAccountImageBytes = start, account
	t.Cleanup(func() { maxStartImageBytes, maxAccountImageBytes = was, all })
}

// heldWith holds a start in phase with an image of size bytes, and returns its request id.
func (f *browseAPI) heldWith(t *testing.T, phase string, size int, change func(*heldStart)) string {
	t.Helper()
	r, id := &f.srv.s.sessionStarts, cloneID()
	key := startKey(f.uid, id)
	if err := r.images.put(key, 0, "image/png", make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	h := heldStart{in: sessionStartInput{RequestID: id, By: "browser", Images: 1}, phase: startStarting, created: time.Now()}
	if change != nil {
		change(&h)
	}
	if _, fresh, err := r.add(key, h); !fresh || err != nil {
		t.Fatal(fresh, err)
	}
	r.active.Done()
	r.update(key, func(h *heldStart) { h.phase = phase })
	return id
}

func (f *browseAPI) imageOf(id string) bool {
	return len(f.srv.s.sessionStarts.images.list(startKey(f.uid, id))) == 1
}

func TestImagesKeepToTheirLimits(t *testing.T) {
	size := len(anImage(""))
	t.Run("one start's", func(t *testing.T) {
		imageLimits(t, 100, 100) // a replaced one counts once in both
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		of := func(n int) string { return strings.Repeat("x", n-size) }
		id := b.attached(t, of(60), of(40))
		put := func(n string, bytes, status int) {
			t.Helper()
			code, out, raw := b.putImage(t, b.cookie, id, n, anImage(of(bytes)), "image/png")
			if code != status || status == http.StatusRequestEntityTooLarge && (out["code"] != "images_too_large" || out["error"] != "Those images are larger than 50 MiB together.") {
				t.Fatalf("%d bytes as %s: %d %s", bytes, n, code, raw)
			}
		}
		put("2", size, http.StatusRequestEntityTooLarge)
		put("1", 41, http.StatusRequestEntityTooLarge)
		f.keeps(t, id, of(60), of(40)) // A refused one leaves the earlier one as it was.
		put("1", 40, http.StatusNoContent)
		put("1", 20, http.StatusNoContent)
		put("2", 20, http.StatusNoContent)
		f.keeps(t, id, of(60), of(20), of(20))
	})
	t.Run("an account's", func(t *testing.T) {
		imageLimits(t, 100, 300)
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		b := f.browser()
		f.creating(refusesTheLaunch)
		shows := strings.Repeat("x", 100-size)
		oldest := b.startsWith(t, f.agent, onStudio(), shows)
		b.fails(t, oldest, "folder_unavailable")
		older := b.startsWith(t, f.agent, onStudio(), shows)
		b.fails(t, older, "folder_unavailable")
		running := f.heldWith(t, startPaused, 90, nil)
		id := b.attached(t, "") // This is what is left.
		if got := b.startEnds(t, oldest); !got.CanRetry || !f.imageOf(oldest) {
			t.Fatalf("the oldest gave way before it had to: %+v", got)
		}
		if code, _, raw := b.putImage(t, b.cookie, id, "1", anImage(""), "image/png"); code != http.StatusNoContent {
			t.Fatal(code, raw)
		}
		if f.imageOf(oldest) || !f.imageOf(older) || !f.imageOf(running) || len(f.imagesKept(t)) != 4 {
			t.Fatalf("still kept: %v", f.imagesKept(t))
		}
		// It stays, to be read and dismissed, and cannot be tried again.
		got := b.startEnds(t, oldest)
		if got.State != "failed" || got.Code != "folder_unavailable" || got.CanRetry || got.CanCopy || got.Images != nil || got.AskedImages != 1 || got.Launch.Prompt != launchTestPrompt {
			t.Fatalf("the start: %+v", got)
		}
		for _, from := range []string{"", "folder"} {
			if status, view, raw := b.again(t, oldest, cloneID(), from); status != http.StatusConflict || view.Code != "images_gone" || view.Sentence != "The images of this start are no longer kept. Start again and attach them." {
				t.Fatal(status, raw)
			}
		}
		f.creating(nil)
		b.starts(t, b.triedAgain(t, older, ""), f.agent)
		b.dismissed(t, oldest)
	})
	// The two that say no are looked at together: when all the failed ones would not make room, none is let go of.
	t.Run("an account's that nothing can give way in", func(t *testing.T) {
		imageLimits(t, 100, 300)
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		for _, phase := range []string{startStarting, startPaused} {
			f.heldWith(t, phase, 100, nil)
		}
		uncertain := f.heldWith(t, startFailed, 60, func(h *heldStart) { h.unanswered = &terminalLaunch{} })
		small := f.heldWith(t, startFailed, size, nil)
		id := cloneID()
		if code, out, raw := b.putImage(t, b.cookie, id, "0", anImage(strings.Repeat("x", 40)), "image/png"); code != http.StatusRequestEntityTooLarge || out["code"] != "images_full" ||
			out["error"] != "The images of your other starts leave no room for this one. Try again once one of them has started." {
			t.Fatal(code, raw)
		}
		if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, small)); !f.imageOf(small) || !f.imageOf(uncertain) || h.imagesGone {
			t.Fatalf("one let go of its images for nothing: %+v", h)
		}
		if kept := f.imagesKept(t); len(kept) != 4 {
			t.Fatalf("something of the refused one is left: %v", kept)
		}
		// Another account has its own room.
		other, err := f.st.CreateUser("images-other@example.test", "Other", "member", "hash")
		if err != nil {
			t.Fatal(err)
		}
		if code, _, raw := b.putImage(t, terminalLogin(t, f.st, other.ID), id, "0", anImage(strings.Repeat("x", 40)), "image/png"); code != http.StatusNoContent {
			t.Fatal(code, raw)
		}
	})
	// A start whose images make room while its retry is planned is refused as one tried later would be.
	t.Run("a start that is about to be tried again", func(t *testing.T) {
		imageLimits(t, 100, 100)
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		r := &f.srv.s.sessionStarts
		old := f.heldWith(t, startFailed, 100, nil)
		retry := func(id string) error {
			h := heldStart{in: sessionStartInput{RequestID: id, By: "browser", Images: 1}, phase: startStarting, replaces: startKey(f.uid, old)}
			_, _, err := r.add(startKey(f.uid, id), h)
			return err
		}
		next, other := cloneID(), startKey(f.uid, cloneID())
		if err := retry(next); err != nil {
			t.Fatal(err)
		}
		// It is held, and has not taken its place yet.
		if err := r.images.put(other, 0, "image/png", anImage("")); err != errImagesFull || !f.imageOf(old) {
			t.Errorf("the images of a start that is tried again gave way: %v", err)
		}
		r.drop(startKey(f.uid, next))
		if err := r.images.put(other, 0, "image/png", anImage("")); err != nil || f.imageOf(old) {
			t.Fatalf("they did not give way: %v", err)
		}
		err := retry(next)
		if err == nil {
			r.drop(startKey(f.uid, next))
		}
		if err != errImagesGone {
			t.Fatalf("held without its images: %v", err)
		}
		if refused := startNotTaken(errImagesGone); refused != errImagesGone {
			t.Fatalf("its page is told %+v", refused)
		}
	})
}

// Images are put, given way to and taken over at once in every order, and none is lost, kept twice or left behind.
func TestImagesAtTheSameMoment(t *testing.T) {
	// The image of each round comes later than the last one's, from before its start is held to after, by how long
	// holding that took a round ago.
	const rounds = 40
	later := func(i int, took time.Duration) time.Duration { return took * time.Duration(i) * 3 / 2 / rounds }
	t.Run("one image twice", func(t *testing.T) {
		imageLimits(t, 100, 100)
		f := serverStarts(t, vmCloneHost{})
		images, id := &f.srv.s.sessionStarts.images, cloneID()
		var all sync.WaitGroup
		var refused sync.Map
		for i := range 20 {
			all.Go(func() {
				// Each fits by itself or in place of another, and no two together.
				if err := images.put(startKey(f.uid, id), i%2*5, "image/png", bytes.Repeat([]byte{byte(i)}, 60)); err != nil {
					refused.Store(err, true)
				}
			})
		}
		all.Wait()
		kept := f.imagesKept(t)
		if _, full := refused.Load(errImagesTooLarge); len(kept) != 1 || !full || len(images.list(startKey(f.uid, id))) != 1 {
			t.Fatalf("kept %q", kept)
		}
		for name, image := range kept {
			if len(image) != 60 || strings.Trim(image, image[:1]) != "" {
				t.Errorf("%s is no whole image: %q", name, image)
			}
		}
	})
	t.Run("two starts' images, with room for one", func(t *testing.T) {
		imageLimits(t, 100, 100)
		f := serverStarts(t, vmCloneHost{})
		images := &f.srv.s.sessionStarts.images
		var all sync.WaitGroup
		var kept, full atomic.Int32
		for range 20 {
			key := startKey(f.uid, cloneID())
			all.Go(func() {
				switch err := images.put(key, 0, "image/png", make([]byte, 60)); err {
				case nil:
					kept.Add(1)
				case errImagesFull:
					full.Add(1)
				}
			})
		}
		all.Wait()
		if files := f.imagesKept(t); kept.Load() != 1 || full.Load() != 19 || len(files) != 1 {
			t.Fatalf("%d kept, %d refused: %q", kept.Load(), full.Load(), files)
		}
	})
	t.Run("an image and the start it is not named in", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		f.creating(refusesTheLaunch)
		r, early, took := &f.srv.s.sessionStarts, 0, time.Duration(0)
		for i := range rounds {
			id, wait := cloneID(), later(i, took)
			key := startKey(f.uid, id)
			if err := r.images.put(key, 0, "image/png", anImage("a zebra")); err != nil {
				t.Fatal(err)
			}
			var late error
			var both sync.WaitGroup
			both.Go(func() {
				time.Sleep(wait)
				late = r.images.put(key, 1, "image/png", anImage("a quokka"))
			})
			both.Go(func() {
				in := sessionStartInput{RequestID: id, Where: "machine", By: "browser", Images: 1, Launch: terminalLaunch{AgentID: f.agent, RequestID: id, Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Prompt: launchTestPrompt}}
				began := time.Now()
				if _, fresh, err := f.srv.s.startFromBrowser(f.uid, in); !fresh || err != nil {
					t.Error(fresh, err)
				}
				took = time.Since(began)
			})
			both.Wait()
			if late == nil {
				early++
			} else if late != errImagesTaken {
				t.Fatal(late)
			}
			r.active.Wait()
			f.keeps(t, id, "a zebra")
			f.browser().dismissed(t, id)
		}
		t.Logf("%d of %d came before their start was held", early, rounds)
	})
	t.Run("the oldest set, for room and for its retry", func(t *testing.T) {
		imageLimits(t, 100, 100)
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		b, r, gave, took := f.browser(), &f.srv.s.sessionStarts, 0, time.Duration(0)
		f.creating(refusesTheLaunch)
		in := sessionStartInput{Where: "machine", By: "browser", Images: 1, Launch: terminalLaunch{AgentID: f.agent, Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Prompt: launchTestPrompt}}
		for i := range rounds {
			in.RequestID = cloneID()
			if err := r.images.put(startKey(f.uid, in.RequestID), 0, "image/png", anImage("a zebra")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := f.srv.s.startFromBrowser(f.uid, in); err != nil {
				t.Fatal(err)
			}
			r.active.Wait()
			next, other, wait := cloneID(), cloneID(), later(i, took)
			var retried, put error
			var both sync.WaitGroup
			race := []func(){
				func() {
					began := time.Now()
					_, _, retried = f.srv.s.retryStart(f.uid, in.RequestID, next, "")
					took = time.Since(began)
				},
				func() {
					time.Sleep(wait)
					put = r.images.put(startKey(f.uid, other), 0, "image/png", make([]byte, 100))
				},
			}
			both.Go(race[i%2])
			both.Go(race[1-i%2])
			both.Wait()
			r.active.Wait()
			switch {
			case retried == nil:
				// It has its images, whatever was refused or, once it had failed again in its turn, let in.
				if h, _ := r.get(startKey(f.uid, next)); h.failure.Code != "folder_unavailable" || f.imageOf(next) == h.imagesGone || (put == nil) != h.imagesGone {
					t.Fatalf("the retry: %+v, the image: %v", h, put)
				}
				b.dismissed(t, next)
			case retried == errImagesGone && put == nil:
				gave++
				b.dismissed(t, in.RequestID)
			default:
				t.Fatalf("the retry: %v, the image: %v", retried, put)
			}
			r.images.drop(startKey(f.uid, other))
			f.keepsNone(t)
		}
		t.Logf("%d of %d gave way before their retry was held", gave, rounds)
	})
	// Between the moment a retry is held and the moment it takes over the images, neither start may lose or leave them.
	between := func(t *testing.T, meanwhile func(f *browseAPI, old, next string)) (*browseAPI, string) {
		t.Helper()
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		old, next, r := f.heldWith(t, startFailed, 20, nil), cloneID(), &f.srv.s.sessionStarts
		h := heldStart{in: sessionStartInput{RequestID: next, By: "browser", Images: 1}, phase: startStarting, replaces: startKey(f.uid, old)}
		if _, _, err := r.add(startKey(f.uid, next), h); err != nil {
			t.Fatal(err)
		}
		r.active.Done()
		meanwhile(f, old, next)
		r.takeOver(startKey(f.uid, old), startKey(f.uid, next))
		if f.srv.s.startKnown(f.uid, old) || f.imageOf(old) {
			t.Fatal("the start that was tried again is still held")
		}
		return f, next
	}
	t.Run("the first start is dismissed as its retry takes over", func(t *testing.T) {
		if f, next := between(t, func(f *browseAPI, old, _ string) {
			f.browser().dismissed(t, old)
			if err := f.srv.s.sessionStarts.images.put(startKey(f.uid, old), 0, "image/png", anImage("another")); err != errImagesTaken {
				t.Errorf("its images could be changed under its retry: %v", err)
			}
		}); !f.imageOf(next) {
			t.Fatal("the retry has no images")
		}
	})
	t.Run("its day runs out as its retry takes over", func(t *testing.T) {
		if f, next := between(t, func(f *browseAPI, _, _ string) { f.srv.s.sessionStarts.sweep(time.Now().Add(25 * time.Hour)) }); !f.imageOf(next) {
			t.Fatal("the retry has no images")
		}
	})
	t.Run("the retry is stopped before it took over", func(t *testing.T) {
		f, _ := between(t, func(f *browseAPI, _, next string) {
			if status, view, raw := f.browser().stop(t, next); status != http.StatusOK || view.State != "stopped" {
				t.Fatal(status, raw)
			}
		})
		f.keepsNone(t)
	})
}

// A start that is held and fails while another image for it is written has its images by then, and does not let go of
// them to make room for that one.
func TestAStartMakesNoRoomForItself(t *testing.T) {
	const size = 80 << 10 // more than a pipe holds, so a write waits for its reader
	imageLimits(t, 2*size, 2*size)
	f := serverStarts(t, vmCloneHost{})
	r, id := &f.srv.s.sessionStarts, cloneID()
	key := startKey(f.uid, id)
	for _, k := range []string{key, startKey(f.uid, cloneID())} {
		if err := r.images.put(k, 0, "image/png", make([]byte, size)); err != nil {
			t.Fatal(err)
		}
	}
	pipe := filepath.Join(f.dir, "start-images", fmt.Sprintf("%d-%s", f.uid, id), "1.part")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	put, opened := make(chan error, 1), make(chan *os.File, 1)
	go func() { put <- r.images.put(key, 1, "image/png", make([]byte, size)) }()
	go func() {
		file, _ := os.Open(pipe)
		opened <- file
	}()
	var writing *os.File
	select {
	case writing = <-opened:
		defer writing.Close()
	case err := <-put:
		t.Fatal("it was refused before it was written: ", err)
	}
	if _, fresh, err := r.add(key, heldStart{in: sessionStartInput{RequestID: id, By: "browser", Images: 1}, phase: startStarting}); !fresh || err != nil {
		t.Fatal(fresh, err)
	}
	r.active.Done()
	r.update(key, func(h *heldStart) { h.phase = startFailed })
	if _, err := io.Copy(io.Discard, writing); err != nil {
		t.Fatal(err)
	}
	if err := <-put; err != errImagesFull {
		t.Errorf("the image was answered %v", err)
	}
	if h, _ := r.get(key); h.imagesGone || !f.imageOf(id) {
		t.Fatalf("the start let go of its images: gone %v, kept %v", h.imagesGone, f.imageOf(id))
	}
}

// The same start posted twice at once has its images once, and the second is told of the first even when that has
// started, and let go of them, before the second looked.
func TestTheSameStartTwiceTakesItsImagesOnce(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesUploads})
	there, r := f.takesImages(t), &f.srv.s.sessionStarts
	const rounds = 30
	for i := range rounds {
		in := sessionStartInput{RequestID: cloneID(), Where: "machine", By: "browser", Images: 1, Launch: terminalLaunch{AgentID: f.agent, Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Prompt: launchTestPrompt}}
		if err := r.images.put(startKey(f.uid, in.RequestID), 0, "image/png", anImage(strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
		var fresh [2]bool
		var errs [2]error
		var both sync.WaitGroup
		for n := range fresh {
			both.Go(func() { _, fresh[n], errs[n] = f.srv.s.startFromBrowser(f.uid, in) })
		}
		both.Wait()
		if errs != [2]error{} || fresh[0] == fresh[1] {
			t.Fatal(fresh, errs)
		}
	}
	f.keepsNone(t)
	if len(there.sent()) != rounds || len(f.createsSent()) != rounds {
		t.Fatalf("%d images and %d creates for %d starts", len(there.sent()), len(f.createsSent()), rounds)
	}
	// The second is held up at the images, past its look for a start that is held, until the first has started.
	in := sessionStartInput{RequestID: cloneID(), Where: "machine", By: "browser", Images: 1, Launch: terminalLaunch{AgentID: f.agent, Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Prompt: launchTestPrompt}}
	var second startView
	var fresh bool
	var err error
	r.images.mu.Lock()
	var both sync.WaitGroup
	both.Go(func() { second, fresh, err = f.srv.s.startFromBrowser(f.uid, in) })
	time.Sleep(50 * time.Millisecond)
	r.mu.Lock()
	r.starts[startKey(f.uid, in.RequestID)] = &heldStart{in: in, phase: startStarted, ended: time.Now()}
	r.mu.Unlock()
	r.images.mu.Unlock()
	both.Wait()
	if err != nil || fresh || second.State != "started" {
		t.Fatalf("the second is told %+v %v %v", second, fresh, err)
	}
}

func TestAnImageIsReadBackOnlyByItsOwner(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesUploads})
	f.takesImages(t)
	b := f.browser()
	login := func(name, role string) string {
		t.Helper()
		u, err := f.st.CreateUser(name+"@example.test", name, role, "hash")
		if err != nil {
			t.Fatal(err)
		}
		return terminalLogin(t, f.st, u.ID)
	}
	other, viewer := login("images-other", "member"), login("images-viewer", "viewer")
	f.creating(refusesTheLaunch)
	id := b.attached(t, "a zebra")
	owners := func() {
		t.Helper()
		w := b.getImage(t, b.cookie, id, "0")
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), anImage("a zebra")) {
			t.Fatalf("the owner reads %d %s", w.Code, w.Body)
		}
		for name, want := range map[string]string{"Content-Type": "image/png", "Content-Disposition": "inline", "Content-Security-Policy": "default-src 'none'; sandbox",
			"Content-Length": strconv.Itoa(len(anImage("a zebra"))), "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
			if got := w.Header().Get(name); got != want {
				t.Errorf("%s: %q, not %q", name, got, want)
			}
		}
	}
	nobodyElse := func() {
		t.Helper()
		if w := b.getImage(t, other, id, "0"); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "zebra") {
			t.Fatalf("another account reads %d %s", w.Code, w.Body)
		}
		if w := b.getImage(t, viewer, id, "0"); w.Code != http.StatusForbidden {
			t.Fatalf("a viewer reads %d %s", w.Code, w.Body)
		}
	}
	owners()
	nobodyElse()
	if code, _, raw := b.putImage(t, viewer, id, "0", anImage("a viewer's"), "image/png"); code != http.StatusForbidden {
		t.Fatal(code, raw)
	}
	// Nor does anything but reet's own page, signed in, send one.
	for name, c := range map[string]struct {
		origin, cookie string
		status         int
	}{
		"another site's page": {"https://elsewhere.example", b.cookie, http.StatusForbidden},
		"no page":             {"", b.cookie, http.StatusForbidden},
		"signed out":          {"https://reet.example", "", http.StatusUnauthorized},
	} {
		if code, _, raw := b.putImageFrom(t, c.origin, c.cookie, id, "0", anImage("a stranger's"), "image/png"); code != c.status {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	f.keeps(t, id, "a zebra")
	// The same id of another account's is another start.
	if code, _, raw := b.putImage(t, other, id, "0", anImage("another's"), "image/png"); code != http.StatusNoContent {
		t.Fatal(code, raw)
	}
	owners()
	if code, _, raw := b.posts(t, id, f.agent, 1, onStudio()); code != http.StatusAccepted {
		t.Fatal(code, raw)
	}
	b.fails(t, id, "folder_unavailable")
	f.srv.SetRemoteTerminals(false) // which does not keep anybody from reading what they have
	owners()
	if code, _, raw := b.putImage(t, b.cookie, cloneID(), "0", anImage(""), "image/png"); code != http.StatusForbidden {
		t.Fatal(code, raw)
	}
}

func TestAnImageIsNamedPlainly(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	b, id := f.browser(), cloneID()
	for _, c := range [][2]string{{id, "20"}, {id, "00"}, {id, "+1"}, {id, "-1"}, {id, "1.png"}, {id, "%2e%2e%2f0"}, {strings.ToUpper(id[:31]) + "Z", "0"}, {id[:31], "0"}, {"..%2f" + id[5:], "0"}} {
		if code, _, raw := b.putImage(t, b.cookie, c[0], c[1], anImage(""), "image/png"); code != http.StatusBadRequest {
			t.Errorf("PUT %v: %d %s", c, code, raw)
		}
		if w := b.getImage(t, b.cookie, c[0], c[1]); w.Code != http.StatusBadRequest {
			t.Errorf("GET %v: %d %s", c, w.Code, w.Body)
		}
	}
	for name, c := range map[string]struct {
		image  []byte
		mime   string
		status int
		code   any
	}{
		"no image":        {[]byte("<svg>"), "image/png", 415, "upload_type"},
		"another type":    {anImage(""), "image/jpeg", 415, "upload_type"},
		"not an image":    {anImage(""), "application/json", 415, "upload_type"},
		"more than 5 MiB": {make([]byte, terminalproto.MaxUploadBytes+1), "image/png", 413, "upload_too_large"},
		"nothing":         {nil, "image/png", 400, nil},
	} {
		if code, out, raw := b.putImage(t, b.cookie, id, "0", c.image, c.mime); code != c.status || out["code"] != c.code {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	f.keepsNone(t)
	if code, _, raw := b.putImage(t, b.cookie, id, "19", anImage(""), "image/png"); code != http.StatusNoContent {
		t.Error(code, raw)
	}
	// It is one of the account's uploads, and counts with them.
	f.srv.s.uploadLimits.rate = auth.NewLimiter(1, time.Minute)
	b.putImage(t, b.cookie, id, "0", anImage(""), "image/png")
	if code, out, raw := b.putImage(t, b.cookie, id, "1", anImage(""), "image/png"); code != http.StatusTooManyRequests || out["code"] != "upload_rate_limited" {
		t.Error(code, raw)
	}
}

func TestLeftoverImagesAreClearedAtStart(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	folder, elsewhere := filepath.Join(f.dir, "start-images"), t.TempDir()
	mode := func(path string, want os.FileMode) {
		t.Helper()
		if info, err := os.Lstat(path); err != nil || info.Mode() != want {
			t.Fatalf("%s: %v %v", path, info, err)
		}
	}
	again := func() *browseAPI {
		t.Helper()
		srv := New(f.st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithRemoteTerminals(true), WithPublicURL("https://reet.example"))
		t.Cleanup(func() { srv.Close() })
		return &browseAPI{srv: srv, st: f.st, dir: f.dir, uid: f.uid, cookie: f.cookie}
	}
	id := f.browser().attached(t, "a zebra")
	mode(folder, os.ModeDir|0o700)
	mode(filepath.Join(folder, fmt.Sprintf("%d-%s", f.uid, id)), os.ModeDir|0o700)
	mode(filepath.Join(folder, fmt.Sprintf("%d-%s", f.uid, id), "0"), 0o600)
	// The server that took it is gone without a word.
	f = again()
	f.keepsNone(t)
	mode(folder, os.ModeDir|0o700)
	if w := f.browser().getImage(t, f.cookie, id, "0"); w.Code != http.StatusNotFound {
		t.Fatal(w.Code)
	}
	// A link in its place is taken away, and what it leads to left alone.
	other := filepath.Join(elsewhere, "theirs")
	if err := os.WriteFile(other, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, folder); err != nil {
		t.Fatal(err)
	}
	f = again()
	mode(folder, os.ModeDir|0o700)
	id = f.browser().attached(t, "a zebra")
	f.keeps(t, id, "a zebra")
	// And a link inside it is not followed out of it, to read or to write.
	set := filepath.Join(folder, fmt.Sprintf("%d-%s", f.uid, id))
	if err := os.Remove(filepath.Join(set, "0")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(set, "0")); err != nil {
		t.Fatal(err)
	}
	if w := f.browser().getImage(t, f.cookie, id, "0"); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "theirs") {
		t.Fatal(w.Code, w.Body)
	}
	if err := os.Symlink(other, filepath.Join(set, "1.part")); err != nil {
		t.Fatal(err)
	}
	const unkept = `{"code":"images_unkept","error":"reet could not keep that image. Try again, or start without images.","message":"reet could not keep that image. Try again, or start without images."}`
	if code, _, raw := f.browser().putImage(t, f.cookie, id, "1", anImage("a quokka"), "image/png"); code != http.StatusInternalServerError || raw != unkept {
		t.Fatal(code, raw)
	}
	// One that could not be kept leaves nothing of a set that has no other.
	id = cloneID()
	set = filepath.Join(folder, fmt.Sprintf("%d-%s", f.uid, id))
	if err := os.Mkdir(set, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(set, "0.part")); err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.browser().putImage(t, f.cookie, id, "0", anImage("a quokka"), "image/png"); code != http.StatusInternalServerError || raw != unkept {
		t.Fatal(code, raw)
	}
	if _, err := os.Lstat(set); !os.IsNotExist(err) {
		t.Fatalf("its folder is left: %v", err)
	}
	if data, err := os.ReadFile(other); err != nil || string(data) != "theirs" {
		t.Fatalf("what the link leads to now reads %q %v", data, err)
	}

	// Where the folder cannot be made, the server starts all the same, and starts without images do.
	logs, images := captureLog(t), &startImages{}
	images.open(other, &f.srv.s.sessionStarts)
	if !strings.Contains(logs.String(), "start images: a start can be given none until reet starts again") {
		t.Fatalf("the log: %q", logs.String())
	}
	if err := images.put(startKey(f.uid, id), 0, "image/png", anImage("")); err != errImagesUnkept {
		t.Fatal(err)
	}
}

// The images went from under a start, as when its disk fails. It says so rather than starting its agent without them,
// and cannot be tried again.
func TestAStartWhoseImagesWereLostSaysSo(t *testing.T) {
	var f *browseAPI
	f = serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads, clone: func() terminalproto.Body {
		images, err := filepath.Glob(filepath.Join(f.dir, "start-images", "*", "0"))
		if err != nil || len(images) != 1 || os.Remove(images[0]) != nil {
			t.Errorf("the images: %v %v", images, err)
		}
		return cloned("acme", "site")
	}})
	there, b := f.takesImages(t), f.browser()
	id := b.startsWith(t, f.agent, inVM(), "a zebra")
	got := b.startEnds(t, id)
	if got.State != "failed" || got.Code != "images_gone" || got.Sentence != errImagesGone.sentence || got.CanRetry || got.CanCopy || len(there.sent()) != 0 || len(f.createsSent()) != 0 {
		t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
	}
	if status, view, raw := b.again(t, id, cloneID(), ""); status != http.StatusConflict || view.Code != "images_gone" {
		t.Fatal(status, raw)
	}
	f.keepsNone(t)
}

// A file that cannot be read just now may be readable later. The start fails as for an image that did not arrive, and its
// images are kept for Try again.
func TestAnImageThatCannotBeReadJustNowIsKept(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesUploads})
	there, b := f.takesImages(t), f.browser()
	id := b.attached(t, "a zebra", "a quokka")
	file := filepath.Join(f.dir, "start-images", fmt.Sprintf("%d-%s", f.uid, id), "1")
	aside := filepath.Join(t.TempDir(), "aside")
	if os.Rename(file, aside) != nil || os.Mkdir(file, 0o700) != nil { // which reads as a fault and not as nothing there
		t.Fatal("the file could not be put aside")
	}
	if code, _, raw := b.posts(t, id, f.agent, 2, onStudio()); code != http.StatusAccepted {
		t.Fatal(code, raw)
	}
	got := b.fails(t, id, "upload_failed")
	if got.Sentence != "The image could not be uploaded." || !got.CanRetry || got.Uncertain || len(got.Images) != 2 || len(f.createsSent()) != 0 {
		t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
	}
	if os.Remove(file) != nil || os.Rename(aside, file) != nil {
		t.Fatal("the file could not be put back")
	}
	f.keeps(t, id, "a zebra", "a quokka")
	b.starts(t, b.triedAgain(t, id, ""), f.agent)
	if sent := there.sent(); len(sent) != 3 || sent[2].Shows != "a quokka" {
		t.Fatalf("sent %+v", sent)
	}
	f.keepsNone(t)
}

// An image that could not be written costs no other start its own.
func TestAnImageThatCannotBeWrittenMakesNoRoom(t *testing.T) {
	imageLimits(t, 100, 100)
	f := serverStarts(t, vmCloneHost{})
	b, old, id := f.browser(), f.heldWith(t, startFailed, 100, nil), cloneID()
	set := filepath.Join(f.dir, "start-images", fmt.Sprintf("%d-%s", f.uid, id))
	if os.Mkdir(set, 0o700) != nil || os.Symlink(t.TempDir(), filepath.Join(set, "0.part")) != nil {
		t.Fatal("no fault could be made")
	}
	if code, out, raw := b.putImage(t, b.cookie, id, "0", anImage(""), "image/png"); code != http.StatusInternalServerError || out["code"] != "images_unkept" {
		t.Fatal(code, raw)
	}
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, old)); h.imagesGone || !f.imageOf(old) || len(f.imagesKept(t)) != 1 {
		t.Fatalf("the failed start: %+v, kept %v", h, f.imagesKept(t))
	}
	if code, _, raw := b.putImage(t, b.cookie, id, "0", anImage("a zebra"), "image/png"); code != http.StatusNoContent {
		t.Fatal(code, raw)
	}
	f.keeps(t, id, "a zebra")
}

// Whoever runs the server is told what is wrong with the images' files, and not whose or which they are.
func TestAFaultOfTheImagesFilesIsLoggedWithoutAName(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	r, id, next := &f.srv.s.sessionStarts, f.browser().attached(t, "a zebra"), cloneID()
	key, set := startKey(f.uid, id), filepath.Join(f.dir, "start-images", fmt.Sprintf("%d-%s", f.uid, id))
	logs := captureLog(t)
	for _, c := range []struct {
		name, line string
		fault      func() error
	}{
		{"written", "one could not be kept: path escapes from parent", func() error {
			if err := os.Symlink(t.TempDir(), filepath.Join(set, "1.part")); err != nil {
				return err
			}
			if err := r.images.put(key, 1, "image/png", anImage("")); err != errImagesUnkept {
				t.Error(err)
			}
			return nil
		}},
		{"read", "one could not be read: is a directory", func() error {
			if err := errors.Join(os.Remove(filepath.Join(set, "0")), os.Mkdir(filepath.Join(set, "0"), 0o700)); err != nil {
				return err
			}
			if _, _, err := r.images.read(key, 0); err == nil {
				t.Error("a folder was read")
			}
			return nil
		}},
		{"moved", "a start's could not go to its retry: no such file or directory", func() error {
			err := os.RemoveAll(set)
			r.images.move(key, startKey(f.uid, next))
			return err
		}},
		{"deleted", "some could not be deleted, and stay until reet starts again: file already closed", func() error {
			err := r.images.put(key, 0, "image/png", anImage(""))
			r.images.folder.Close()
			r.images.drop(key)
			return err
		}},
		{"made", "a start can be given none until reet starts again: not a directory", func() error {
			file := filepath.Join(t.TempDir(), "a file")
			err := os.WriteFile(file, nil, 0o600)
			(&startImages{}).open(file, r)
			return err
		}},
	} {
		before := logs.String()
		if err := c.fault(); err != nil {
			t.Fatal(c.name, err)
		}
		said := strings.TrimPrefix(logs.String(), before)
		if !strings.HasSuffix(said, " start images: "+c.line+"\n") {
			t.Errorf("%s: %q", c.name, said)
		}
	}
	for _, name := range []string{f.dir, "start-images", id, next, ".part", "a file"} {
		if strings.Contains(logs.String(), name) {
			t.Errorf("the log names %q: %s", name, logs.String())
		}
	}
}

// What a start holds before its session is created is in memory and in the images' own folder, and nowhere else.
func TestAHeldStartIsNowhereOnDisk(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesUploads})
	there, b := f.takesImages(t), f.browser()
	logs := captureLog(t)
	written := make(chan struct{})
	there.answers(terminalproto.UploadFailed, func(int) { <-written })
	ask := inVM()
	ask["prompt"], ask["title"], ask["tool"], ask["structured"] = "count the zebrafinch nests", "", "opencode", true
	id := b.startsWith(t, f.agent, ask, "a quokkaburra")
	b.told(t, id, "then feed the pademelons")
	close(written)
	b.fails(t, id, "upload_failed")
	f.keeps(t, id, "a quokkaburra")
	b.mustHold(t, id, "then feed the pademelons")
	const key = "0123456789abcdef0123456789abcdef"
	sealer, err := backup.NewSealer(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	copies := backup.New(f.st, backup.Config{Dir: t.TempDir(), Sealer: sealer, Usable: true, KeySource: "test", Key: key})
	copied := map[string][]byte{}
	for name, take := range map[string]func() (backup.Item, int64, error){
		"the server's copy": func() (backup.Item, int64, error) {
			item, err := copies.RunInstance(t.Context(), "manual")
			return item, 0, err
		},
		"the account's copy": func() (backup.Item, int64, error) {
			item, err := copies.RunUser(t.Context(), f.uid, "manual")
			return item, f.uid, err
		},
	} {
		item, owner, err := take()
		if err != nil {
			t.Fatal(name, err)
		}
		if _, copied[name], err = copies.DownloadWithPassword(t.Context(), owner, item.ID, ""); err != nil || len(copied[name]) == 0 {
			t.Fatal(name, len(copied[name]), err)
		}
	}
	if !bytes.Contains(copied["the server's copy"], []byte("SQLite format 3")) || !bytes.Contains(copied["the server's copy"], []byte(id)) {
		t.Fatal("the server's copy is not one that can be read here")
	}
	for _, secret := range []string{"zebrafinch", "quokkaburra", "pademelon"} {
		for _, found := range filesContain(t, f.dir, secret) {
			if !strings.HasPrefix(found, filepath.Join(f.dir, "start-images")+"/") {
				t.Errorf("on disk in %s", found)
			}
		}
		for name, data := range copied {
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
		if strings.Contains(logs.String(), secret) {
			t.Errorf("%q was logged", secret)
		}
	}
}
