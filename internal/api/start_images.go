package api

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The images that a start's person attached. The browser sends them before it posts the start, whose machine may not be
// there for minutes. They wait in files beside the database, go to the machine just before the agent starts, and are
// deleted once it has. Only their account, their start's id and their number name them.

const (
	// maxStartImages is how many images one start may be given, as its form allows.
	maxStartImages = 20
	// startImagesKept is how long images wait for a start to take them.
	startImagesKept   = time.Hour
	startImagesFolder = "start-images"
)

var (
	// maxStartImageBytes is what the images of one start may come to, which is the form's own limit.
	maxStartImageBytes = 50 << 20
	// maxAccountImageBytes is what those of all of an account's starts may come to.
	maxAccountImageBytes = 200 << 20
)

var (
	errImagesTaken    = &projectRefusal{http.StatusConflict, "images_taken", "", "This start has its images already.", ""}
	errImagesMissing  = &projectRefusal{http.StatusConflict, "images_missing", "", "Not every image arrived. Attach them again.", ""}
	errImagesGone     = &projectRefusal{http.StatusConflict, "images_gone", "", "The images of this start are no longer kept. Start again and attach them.", ""}
	errImagesTooLarge = &projectRefusal{http.StatusRequestEntityTooLarge, "images_too_large", "", "Those images are larger than 50 MiB together.", ""}
	errImagesFull     = &projectRefusal{http.StatusRequestEntityTooLarge, "images_full", "", "The images of your other starts leave no room for this one. Try again once one of them has started.", ""}
	errImagesUnkept   = &projectRefusal{http.StatusInternalServerError, "images_unkept", "", "reet could not keep that image. Try again, or start without images.", ""}
)

// unsentImages stands in a launch for images that are not on its machine yet: until then its prompt is checked as one
// that names some, which may be a single word or none.
var unsentImages = []string{"/reet/image"}

// startImage is one image of a start, as its page reads it.
type startImage struct {
	Mime string `json:"mime"`
	Size int    `json:"size"`
}

// startImages keeps the images of every account's starts, by the key of the start. A start that is held has its
// images already, and takes no more. The zero value keeps none.
type startImages struct {
	mu     sync.Mutex // taken before the registry's lock, never while that is held
	sets   map[string]imageSet
	folder *os.Root // nothing is read or written outside it; nil when it could not be made
	starts *sessionStarts
}

type imageSet struct {
	files map[int]startImage
	at    time.Time // when the last of them came, or the start that names them was posted
}

func (set imageSet) size() (n int) {
	for _, image := range set.files {
		n += image.Size
	}
	return n
}

// imageFolder is the folder of a start's images, and imageFile the file of one, inside startImages' own.
func imageFolder(key string) string      { return strings.ReplaceAll(key, "/", "-") }
func imageFile(key string, n int) string { return imageFolder(key) + "/" + strconv.Itoa(n) }

// logImages says what went wrong with the images' files and the bare cause of it: the errors around that name the file,
// and with it an account and a start.
func logImages(what string, err error) {
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		err = cause
	}
	log.Printf("start images: %s: %v", what, err)
}

// open makes the folder in dir afresh: what an earlier server left in it belongs to starts that went with that server.
// When it cannot, no image is taken until the server starts again.
func (im *startImages) open(dir string, starts *sessionStarts) {
	im.starts = starts
	data, err := os.OpenRoot(dir)
	if err == nil {
		defer data.Close()
		err = data.RemoveAll(startImagesFolder)
	}
	if err == nil {
		err = data.Mkdir(startImagesFolder, 0o700)
	}
	if err == nil {
		im.folder, err = data.OpenRoot(startImagesFolder)
	}
	if err != nil {
		logImages("a start can be given none until reet starts again", err)
	}
}

// close deletes them all, as no start outlives the server.
func (im *startImages) close() {
	im.mu.Lock()
	defer im.mu.Unlock()
	for key := range im.sets {
		im.remove(key)
	}
	if im.folder != nil {
		im.folder.Close()
		im.folder = nil
	}
}

// put keeps image n of the start under key, in place of an earlier one. Where the account has no room left, its oldest
// failed starts let go of theirs.
func (im *startImages) put(key string, n int, mime string, data []byte) error {
	im.mu.Lock()
	defer im.mu.Unlock()
	if im.starts.ownsImages(key) {
		return errImagesTaken
	}
	account, _, _ := strings.Cut(key, "/")
	sizes, all := map[string]int{}, len(data)-im.sets[key].files[n].Size
	for k, set := range im.sets {
		if strings.HasPrefix(k, account+"/") {
			sizes[k] = set.size()
			all += sizes[k]
		}
	}
	if sizes[key]-im.sets[key].files[n].Size+len(data) > maxStartImageBytes {
		return errImagesTooLarge
	}
	delete(sizes, key) // It makes no room for itself: a start may be held under key by now, and have failed.
	if im.folder == nil {
		return errImagesUnkept
	}
	// Under another name until it is whole and has its room: until then a failure leaves an earlier one, and other
	// starts' images, as they were.
	file := imageFile(key, n)
	part := file + ".part"
	defer func() { // Once the image is kept there is no such file, and the folder is not empty.
		_ = im.folder.Remove(part)
		_ = im.folder.Remove(imageFolder(key))
	}()
	err := im.folder.MkdirAll(imageFolder(key), 0o700)
	if err == nil {
		err = im.folder.WriteFile(part, data, 0o600)
	}
	if over := all - maxAccountImageBytes; err == nil && over > 0 {
		gone := im.starts.giveUpImages(sizes, over)
		if gone == nil {
			return errImagesFull
		}
		for _, k := range gone {
			im.remove(k)
		}
	}
	if err == nil {
		err = im.folder.Rename(part, file)
	}
	if err != nil {
		logImages("one could not be kept", err)
		return errImagesUnkept
	}
	set := im.sets[key]
	if set.files == nil {
		set.files = map[int]startImage{}
	}
	set.files[n], set.at = startImage{mime, len(data)}, time.Now()
	if im.sets == nil {
		im.sets = map[string]imageSet{}
	}
	im.sets[key] = set
	return nil
}

// arrived reports whether the first n images of the start under key are there, and has them wait for it anew.
func (im *startImages) arrived(key string, n int) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	set, kept := im.sets[key]
	for i := range n {
		if _, ok := set.files[i]; !ok {
			return false
		}
	}
	if kept {
		set.at = time.Now()
		im.sets[key] = set
	}
	return true
}

// trim drops what the start under key, held by now, was sent beyond the first n images, which are all that it named.
func (im *startImages) trim(key string, n int) {
	im.mu.Lock()
	defer im.mu.Unlock()
	if n == 0 {
		im.remove(key)
		return
	}
	for i := range im.sets[key].files {
		if i >= n {
			delete(im.sets[key].files, i)
			_ = im.folder.Remove(imageFile(key, i))
		}
	}
}

// list is the images of the start under key, in their order.
func (im *startImages) list(key string) (images []startImage) {
	im.mu.Lock()
	defer im.mu.Unlock()
	for n := range maxStartImages {
		if image, ok := im.sets[key].files[n]; ok {
			images = append(images, image)
		}
	}
	return images
}

// read is image n of the start under key, and its type. It is errImagesGone when that is there no more; any other error
// may pass.
func (im *startImages) read(key string, n int) ([]byte, string, error) {
	im.mu.Lock()
	defer im.mu.Unlock()
	image, ok := im.sets[key].files[n]
	if !ok {
		return nil, "", errImagesGone
	}
	data, err := im.folder.ReadFile(imageFile(key, n))
	if err != nil {
		logImages("one could not be read", err)
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = errImagesGone
	}
	return data, image.Mime, err
}

// move gives the images of the start under from, and no others, to the one under to, which tries it again.
func (im *startImages) move(from, to string) {
	im.mu.Lock()
	defer im.mu.Unlock()
	im.remove(to)
	set, ok := im.sets[from]
	if !ok {
		return
	}
	if err := im.folder.Rename(imageFolder(from), imageFolder(to)); err != nil {
		logImages("a start's could not go to its retry", err)
		im.remove(from) // The new start finds none, and says so.
		return
	}
	delete(im.sets, from)
	im.sets[to] = set
}

// drop deletes the images of the start under key.
func (im *startImages) drop(key string) {
	im.mu.Lock()
	defer im.mu.Unlock()
	im.remove(key)
}

// sweep deletes the images that no start had taken by an hour after they came.
func (im *startImages) sweep(now time.Time) {
	im.mu.Lock()
	defer im.mu.Unlock()
	for key, set := range im.sets {
		if now.Sub(set.at) > startImagesKept && !im.starts.ownsImages(key) {
			im.remove(key)
		}
	}
}

// remove is drop for a caller that holds mu.
func (im *startImages) remove(key string) {
	if _, ok := im.sets[key]; !ok {
		return
	}
	delete(im.sets, key)
	if err := im.folder.RemoveAll(imageFolder(key)); err != nil {
		logImages("some could not be deleted, and stay until reet starts again", err)
	}
}

// keepsImages reports whether the start h needs its images yet: until it has a session or was stopped, and once it has
// failed for as long as it can be tried again with them.
func (h *heldStart) keepsImages() bool {
	return startRunning(h.phase) || h.phase == startFailed && !h.imagesGone
}

// ownsImages reports whether a start has the images under key: the one of that key, or one that tries it again and is
// about to take them over. Nobody can add to those of a deleted account either.
func (r *sessionStarts) ownsImages(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	account, _, _ := strings.Cut(key, "/")
	return r.starts[key] != nil || r.triedAgain(key) || r.gone[account]
}

// giveUpImages has the oldest failed starts among those of sizes let go of their images, until need bytes are free, and
// returns their keys. It is none when all of them together would not free as much. It leaves a start that is being tried
// again, and one that may have an agent: that one is asked about again before anybody can know whether it needs them.
func (r *sessionStarts) giveUpImages(sizes map[string]int, need int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var failed []string
	for key := range sizes {
		if h := r.starts[key]; h != nil && h.phase == startFailed && h.unanswered == nil && !r.triedAgain(key) {
			failed = append(failed, key)
		}
	}
	slices.SortFunc(failed, func(a, b string) int {
		return cmp.Or(r.starts[a].ended.Compare(r.starts[b].ended), cmp.Compare(a, b))
	})
	for i, key := range failed {
		if need -= sizes[key]; need > 0 {
			continue
		}
		for _, key := range failed[:i+1] {
			r.starts[key].imagesGone = true
		}
		return failed[:i+1]
	}
	return nil
}

// uploadFailure is why an image did not reach a machine, which a start says in the words of the upload routes.
type uploadFailure struct{ error }

func (e uploadFailure) Unwrap() error { return e.error }

// imagesRefused is why the machine that in names cannot be sent its images, by what that machine last reported. A VM
// that has still to be made or woken says it once it is there.
func (s *server) imagesRefused(uid int64, in sessionStartInput) error {
	if in.Images == 0 || in.Where != "machine" {
		return nil
	}
	if err := s.uploadsRefused(uid, in.Launch.AgentID); err != nil {
		return uploadFailure{err}
	}
	return nil
}

// sendImages puts the images of the start h, held under key, on the machine of launch, whose prompt names them. It
// sends no more of them once h was stopped, and h fails when one does not arrive. The time that takes is the last
// step's: all that is there before it is there.
func (s *server) sendImages(ctx context.Context, uid int64, key string, h *heldStart, launch *terminalLaunch) {
	if h.in.Images == 0 || h.launched {
		return // A create that is sent again names those its machine was sent the first time.
	}
	fail := func(err error) {
		why := s.createFailureOf(err, uid, launch.AgentID, launch.Tool)
		if ctx.Err() != nil {
			why = createFailure{Sentence: sentenceShuttingDown}
		}
		s.sessionStarts.failBeforeLaunch(key, false, why)
	}
	launch.images = nil
	for n := range h.in.Images {
		goesOn := false
		s.sessionStarts.update(key, func(h *heldStart) {
			if goesOn = h.phase == startStarting; goesOn && n == 0 {
				h.reachLastStep(false)
			}
		})
		if !goesOn {
			return
		}
		data, mime, err := s.sessionStarts.images.read(key, n)
		if err == errImagesGone {
			s.sessionStarts.update(key, func(h *heldStart) { h.imagesGone = true })
			fail(err)
			return
		}
		if err != nil {
			fail(uploadFailure{terminalbroker.ErrUploadFailed})
			return
		}
		call, cancel := context.WithTimeout(ctx, uploadRequestTimeout)
		path, err := s.terminals.UploadLaunch(call, uid, launch.AgentID, data, mime)
		cancel()
		if err != nil {
			fail(uploadFailure{err})
			return
		}
		s.auditTerminalLaunchUpload(uid, launch.AgentID, mime, len(data))
		launch.images = append(launch.images, path)
	}
}

// startImageOf is the image that a request names.
func (s *server) startImageOf(r *http.Request) (key string, n int, ok bool) {
	id := r.PathValue("id")
	n, err := strconv.Atoi(r.PathValue("n"))
	ok = err == nil && n >= 0 && n < maxStartImages && strconv.Itoa(n) == r.PathValue("n") && startRequestID.MatchString(id)
	return startKey(s.uid(r), id), n, ok
}

// terminalStartImagePut takes one image of a start that its page is about to post.
func (s *server) terminalStartImagePut(w http.ResponseWriter, r *http.Request) {
	key, n, ok := s.startImageOf(r)
	if !ok {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	declared, release, ok := s.beginUpload(w, r)
	if !ok {
		return
	}
	defer release()
	uid := s.uid(r)
	_, held, err := s.browserStartHeld(uid, r.PathValue("id")) // before five megabytes are read, and put looks again
	if held {
		err = errImagesTaken
	}
	if err != nil {
		s.terminalCreateError(w, err, uid, "", "")
		return
	}
	data, mime, ok := s.readUploadImage(w, r, declared)
	if !ok {
		return
	}
	if err := s.sessionStarts.images.put(key, n, mime, data); err != nil {
		s.terminalCreateError(w, err, uid, "", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// terminalStartImage gives its owner an image of a start back.
func (s *server) terminalStartImage(w http.ResponseWriter, r *http.Request) {
	key, n, ok := s.startImageOf(r)
	if !ok {
		terminalError(w, terminalproto.ErrInvalid)
		return
	}
	data, mime, err := s.sessionStarts.images.read(key, n)
	if err != nil {
		writeErr(w, http.StatusNotFound, "reet no longer holds that image.")
		return
	}
	writeImage(w, mime, data)
}
