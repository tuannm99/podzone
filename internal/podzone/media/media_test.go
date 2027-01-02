package media_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog"
	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/limits"
	"github.com/tuannm99/podzone/internal/podzone/media"
	"github.com/tuannm99/podzone/internal/podzone/media/mediatest"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
	"github.com/tuannm99/podzone/internal/podzone/showcase"
)

const templatesFolder = "../../../deployments/mockup-templates"

type object = shoptest.Object

// studio is a shop with a template and somebody who designs.
type studio struct {
	*shoptest.Shop
	template uuid.UUID
	designer *permission.RequestContext
}

func newStudio(t *testing.T, database string, sides ...string) *studio {
	t.Helper()
	s := &studio{Shop: shoptest.New(t, database)}
	created, err := catalog.Import(t.Context(), s.Files, mediatest.Shirt(t, templatesFolder, sides))
	require.NoError(t, err)
	require.True(t, created)
	latest, err := blanks.Latest(t.Context(), s.Files)
	require.NoError(t, err)
	require.Len(t, latest, 1)
	for _, id := range latest {
		s.template = id
	}
	s.designer = s.As(roles.Designer)
	return s
}

func square(t *testing.T, size int, fill color.Color) []byte {
	t.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			picture.Set(x, y, fill)
		}
	}
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, picture))
	return out.Bytes()
}

var blue = color.NRGBA{B: 255, A: 255}

const (
	testTimeout = 30 * time.Second
	testPause   = 10 * time.Millisecond
)

func (s *studio) do(entity, name string, id uuid.UUID, in object) (object, error) {
	return s.Run(s.designer, entity, name, id, in)
}

func (s *studio) must(entity, name string, id uuid.UUID, in object) object {
	s.T.Helper()
	out, err := s.do(entity, name, id, in)
	require.NoError(s.T, err)
	return out
}

func (s *studio) upload(file []byte, drawn bool) uuid.UUID {
	s.T.Helper()
	out := s.must(entities.Pictures, entities.ActionUpload, uuid.Nil, object{
		"storeId": s.Store, "name": "Sun", "bytes": max(len(file), 1), "drawn": drawn,
	})
	s.send(out, file)
	id := uuid.MustParse(out["id"].(string))
	s.must(entities.Pictures, entities.ActionUploaded, id, nil)
	require.Equal(s.T, "checking", s.Get(entities.Pictures, id)["status"])
	s.Work()
	return id
}

// send puts the parts of a file where the links say.
func (s *studio) send(upload object, file []byte) {
	s.T.Helper()
	size := int(upload["partBytes"].(float64))
	for index, url := range upload["urls"].([]any) {
		part := file[min(index*size, len(file)):min((index+1)*size, len(file))]
		require.NoError(s.T, s.Files.Put(s.T.Context(), s.Tenant, url.(string), part, "image/png"))
	}
}

// later does the jobs that were asked for another day.
func (s *studio) later() {
	s.T.Helper()
	s.Work()
	_, err := s.Pool.Exec(s.T.Context(), `UPDATE meta_queue_jobs SET available_at = now() WHERE status = 'queued'`)
	require.NoError(s.T, err)
	s.Work()
}

func (s *studio) object(key string) []byte {
	s.T.Helper()
	data, found, err := s.Files.Get(s.T.Context(), s.Tenant, key)
	require.NoError(s.T, err)
	require.True(s.T, found, key)
	return data
}

func (s *studio) exists(key string) bool {
	found, err := s.Files.Exists(s.T.Context(), s.Tenant, key)
	require.NoError(s.T, err)
	return found
}

// layer is a square picture in the middle of a side.
func layer(name string, picture uuid.UUID, opacity string, width float64) string {
	return fmt.Sprintf(`{"id":%[1]q,"type":"image","name":%[1]q,"hidden":false,"locked":false,"opacity":%[3]s,`+
		`"blend":"normal","pictureId":%[2]q,"flipX":false,"flipY":false,"x":152.4,"y":203.2,`+
		`"width":%[4]g,"height":%[4]g,"rotation":0}`, name, picture, opacity, width)
}

func front(layers ...string) rawJSON {
	return rawJSON(`{"version":1,"places":{"front":{"layers":[` + strings.Join(layers, ",") + `],"guides":[]}}}`)
}

type rawJSON string

func (r rawJSON) MarshalJSON() ([]byte, error) { return []byte(r), nil }

func (s *studio) save(product uuid.UUID, version any, document rawJSON) (uuid.UUID, any, error) {
	out, err := s.do(entities.Designs, entities.ActionSave, uuid.Nil, object{
		"productId": product, "templateId": s.template, "document": document, "version": version,
	})
	if err != nil {
		return uuid.Nil, nil, err
	}
	return uuid.MustParse(out["id"].(string)), out["version"], nil
}

func (s *studio) publish(product uuid.UUID, version any, document rawJSON) (revision uuid.UUID, now any) {
	s.T.Helper()
	id, version, err := s.save(product, version, document)
	require.NoError(s.T, err)
	out := s.must(entities.Designs, entities.ActionPublish, id, object{"version": version})
	return uuid.MustParse(out["revisionId"].(string)), out["version"]
}

func (s *studio) images(revision uuid.UUID) (images []object, problems []any) {
	s.T.Helper()
	out := s.must(entities.Revisions, entities.ActionImages, revision, nil)
	for _, image := range out["images"].([]any) {
		images = append(images, image.(object))
	}
	require.Len(s.T, out["needs"], len(out["problems"].([]any)))
	return images, out["needs"].([]any)
}

func (s *studio) age(table string, id any, days int) {
	s.T.Helper()
	_, err := s.Pool.Exec(context.Background(), fmt.Sprintf(
		`UPDATE pod.%s SET created_at = created_at - $1 * interval '1 day' WHERE $2::text IS NULL OR id::text = $2`,
		table,
	), days, id)
	require.NoError(s.T, err)
}

func TestUpload(t *testing.T) {
	s := newStudio(t, "media_upload", "front")
	file := square(t, 2500, blue)
	id := s.upload(file, false)
	picture := s.Get(entities.Pictures, id)
	require.Equal(t, "ready", picture["status"], picture["problem"])
	require.EqualValues(t, 2500, picture["width"])
	require.EqualValues(t, 2000, picture["previewWidth"])
	require.Len(t, picture["sha256"], 64)
	links := s.must(entities.Pictures, entities.ActionLinks, uuid.Nil, object{"ids": []any{id, uuid.New(), "x"}})
	require.Len(t, links["pictures"], 1)
	original := links["pictures"].([]any)[0].(object)["originalUrl"].(string)
	require.Equal(t, file, s.object(original))

	require.Equal(t, "pictures/"+id.String()+"/original.png", original)
	require.Zero(t, s.Files.Uploads())
	s.must(entities.Pictures, entities.ActionUploaded, id, nil)
	s.Work()
	require.Equal(t, file, s.object(original))

	for name, test := range map[string]struct {
		file   []byte
		reason string
	}{
		"not a PNG": {[]byte("<svg onload=alert(1)>"), "not a PNG"},
		"cut off":   {file[:len(file)-30], "damaged"},
	} {
		bad := s.Get(entities.Pictures, s.upload(test.file, false))
		require.Equal(t, "rejected", bad["status"], name)
		require.Contains(t, bad["problem"], test.reason, name)
	}
	for field, in := range map[string]object{
		"name": {"storeId": s.Store, "name": " ", "bytes": 1}, "bytes": {"storeId": s.Store, "name": "x", "bytes": 201 << 20},
	} {
		_, err := s.do(entities.Pictures, entities.ActionUpload, uuid.Nil, in)
		shoptest.RequireError(t, err, 422, field)
	}
	missing := s.must(entities.Pictures, entities.ActionUpload, uuid.Nil,
		object{"storeId": s.Store, "name": "x", "bytes": 5})
	_, err := s.do(entities.Pictures, entities.ActionUploaded, uuid.MustParse(missing["id"].(string)), nil)
	shoptest.RequireError(t, err, 409, "")
	require.Equal(t, 1, s.Files.Uploads())

	// What never became a picture is gone a day later.
	s.later()
	require.Zero(t, s.Files.Uploads())
	left := s.List(entities.Pictures, entities.StoreField, s.Store)
	require.Len(t, left, 1)
	require.Equal(t, id, left[0].ID)
	require.True(t, s.exists(original))

	// Who may not design may still look.
	in := object{"storeId": s.Store, "name": "x", "bytes": 5}
	_, err = s.Run(s.As(roles.Viewer), entities.Pictures, entities.ActionUpload, uuid.Nil, in)
	shoptest.RequireError(t, err, 403, "")
	other := s.Add(entities.Stores, object{"name": "Other"})
	in["storeId"] = other
	_, err = s.do(entities.Pictures, entities.ActionUpload, uuid.Nil, in)
	shoptest.RequireError(t, err, 403, "")
	_, err = s.Records.Create(t.Context(), entities.Pictures, shoptest.Data(picture), s.Admin, nil)
	shoptest.RequireError(t, err, 403, "")
}

func TestPicturesHaveSoMuchRoom(t *testing.T) {
	s := newStudio(t, "media_room", "front")
	s.Limits = map[string]int64{limits.PictureGB: 1}
	ask := func() error {
		_, err := s.do(entities.Pictures, entities.ActionUpload, uuid.Nil,
			object{"storeId": s.Store, "name": "x", "bytes": 200 << 20})
		return err
	}
	var group sync.WaitGroup
	refused := make([]error, 8)
	for i := range refused {
		group.Go(func() { refused[i] = ask() })
	}
	group.Wait()
	made := 0
	for _, err := range refused {
		if err == nil {
			made++
			continue
		}
		shoptest.RequireError(t, err, 409, "")
		require.ErrorContains(t, err, "at most 1 GB")
	}
	require.Equal(t, 5, made)
	space := s.must(entities.Pictures, entities.ActionSpace, uuid.Nil, nil)
	require.EqualValues(t, 1<<30, space["maxBytes"])

	s.Limits[limits.PictureGB] = 0
	require.NoError(t, ask())
	space = s.must(entities.Pictures, entities.ActionSpace, uuid.Nil, nil)
	require.EqualValues(t, 0, space["maxBytes"])
}

func TestFromADesignToAnOrder(t *testing.T) {
	s := newStudio(t, "media_flow", "front")
	s.Partner("Printer", "7", "2", "t-shirt")
	product, variants := s.Product("tee", "t-shirt", "8", "20", nil, "White", "Black")
	sun := s.upload(square(t, 1000, blue), false)

	unprinted := s.Place(s.Order(variants[0]))
	require.Nil(t, s.lineOf(unprinted)["revisionId"])

	document := front(layer("sun", sun, "1", 127))
	revision, version := s.publish(product, 0, document)
	images, problems := s.images(revision)
	require.Empty(t, images)
	require.Contains(t, problems, object{"code": "print", "detail": "front"})
	_, err := s.do(entities.Revisions, entities.ActionApprove, revision, nil)
	shoptest.RequireError(t, err, 409, "")
	_, err = s.do(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"Purple"}})
	shoptest.RequireError(t, err, 409, "", "a color that the template does not have")

	out := s.must(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"WHITE", "black"}})
	require.EqualValues(t, 3, out["asked"])
	out = s.must(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"White"}})
	require.EqualValues(t, 0, out["asked"], "they are on their way")
	s.Work()
	images, problems = s.images(revision)
	require.Len(t, images, 3)
	require.Empty(t, problems)
	for _, one := range images {
		require.Equal(t, "done", one["status"], one["problem"])
		decoded, _, err := image.Decode(bytes.NewReader(s.object(one["url"].(string))))
		require.NoError(t, err)
		if one["kind"] == "print" {
			require.Equal(t, image.Pt(3600, 4800), decoded.Bounds().Size())
			continue
		}
		require.Equal(t, image.Pt(2000, 2000), decoded.Bounds().Size())
		r, _, b, _ := decoded.At(1000, 880).RGBA()
		require.Greater(t, b, 3*r)
	}
	s.must(entities.Revisions, entities.ActionApprove, revision, nil)
	s.must(entities.Revisions, entities.ActionApprove, revision, nil)
	public := s.onItsPage(product)
	require.Len(t, public, 2, "a photo in each color, and no print file")
	for _, photo := range public {
		require.Contains(t, urls(images), strings.Replace(photo.URL, "/public/photos/", "images/", 1))
		require.Equal(t, 404, s.guest(uuid.New(), photo.URL).Code, "another workspace")
		require.Equal(t, 404, s.guest(uuid.Nil, photo.URL).Code, "no workspace")
		require.Equal(t, 200, s.guest(s.Tenant, photo.URL).Code)
		answer := s.guest(s.Tenant, photo.SmallURL)
		require.Equal(t, 200, answer.Code)
		require.Equal(t, "image/jpeg", answer.Header().Get("Content-Type"))
		require.Contains(t, answer.Header().Get("Cache-Control"), "immutable")
		small, _, err := image.Decode(answer.Body)
		require.NoError(t, err)
		require.Equal(t, image.Pt(600, 600), small.Bounds().Size())
		require.Contains(t, []string{"White", "Black"}, photo.Color)
	}
	for _, one := range images {
		if one["kind"] == "print" {
			file := strings.Replace(one["url"].(string), "images/", "/public/photos/", 1)
			require.Equal(t, 404, s.guest(s.Tenant, file).Code, "a print file is for the store")
		}
	}
	require.Equal(t, 404, s.guest(s.Tenant, public[0].URL+"x").Code)
	require.Equal(t, 404, s.guest(s.Tenant, "/public/photos/x/"+strings.Repeat("a", 64)+".jpg").Code)
	require.Equal(t, 404, s.guest(s.Tenant,
		"/public/photos/"+s.Store.String()+"/"+strings.Repeat("a", 64)+".jpg").Code)
	viewer, bare := s.As(roles.Viewer), s.Add(entities.Products, object{
		"storeId": s.Store, "title": "Bare", "productType": "mug", "currency": "USD",
	})
	list, err := s.Run(viewer, entities.Products, entities.ActionPhotos, uuid.Nil, object{
		"ids": []uuid.UUID{bare, product},
	})
	require.NoError(t, err)
	listed := list["products"].([]any)
	require.Equal(t, bare.String(), listed[0].(object)["id"])
	require.Empty(t, listed[0].(object)["photos"], "no design is approved")
	require.Len(t, listed[1].(object)["photos"], 2)
	require.Contains(t, urls(images), listed[1].(object)["photos"].([]any)[0].(object)["url"])
	for name, ids := range map[string][]uuid.UUID{"none": {}, "unknown": {product, uuid.New()}} {
		_, err = s.Run(viewer, entities.Products, entities.ActionPhotos, uuid.Nil, object{"ids": ids})
		require.Error(t, err, name)
	}
	first := s.Place(s.Order(variants[1]))
	require.Equal(t, revision.String(), s.lineOf(first)["revisionId"])
	sheet, err := s.Run(s.As(roles.Operator), entities.Fulfillments, entities.ActionSheet, uuid.Nil, object{
		"ids": []uuid.UUID{s.List(entities.Fulfillments, "orderId", first)[0].ID},
	})
	require.NoError(t, err)
	printed := sheet["work"].([]any)[0].(object)["lines"].([]any)[0].(object)["files"].([]any)
	require.Len(t, printed, 1)
	require.Equal(t, "front", printed[0].(object)["side"])
	require.Contains(t, urls(images), printed[0].(object)["url"])

	// Equal images of another revision need no work.
	again, version := s.publish(product, version, document)
	s.must(entities.Revisions, entities.ActionRender, again, object{"colors": []any{"White", "Black"}})
	s.Work()
	copies, problems := s.images(again)
	require.Empty(t, problems)
	require.ElementsMatch(t, urls(images), urls(copies))
	s.must(entities.Revisions, entities.ActionApprove, again, nil)
	require.Equal(t, "replaced", s.Get(entities.Revisions, revision)["status"])
	require.Equal(t, again.String(), s.lineOf(s.Place(s.Order(variants[1])))["revisionId"])
	require.Equal(t, revision.String(), s.lineOf(first)["revisionId"], "an order keeps its design")

	// A second print has the design of the first, or the one that is approved now.
	work := s.List(entities.Fulfillments, entities.OrderField, first)[0].ID
	for _, want := range []struct {
		fresh    bool
		revision uuid.UUID
	}{{false, revision}, {true, again}} {
		operate := func(name string, in object) object {
			out, err := s.Run(s.As(roles.Operator), entities.Fulfillments, name, work, in)
			require.NoError(t, err)
			return out
		}
		operate(entities.ActionShip, object{"shipmentStatus": "in_transit", "carrier": "DHL"})
		operate(entities.ActionOpenIssue, object{"issueType": "artwork_issue"})
		made := operate(entities.ActionPrintAgain, object{
			"partnerId": s.Get(entities.Fulfillments, work)["partnerId"], "newDesign": want.fresh,
			"lines": []object{{"lineId": s.List(entities.OrderLines, "fulfillmentId", work)[0].ID, "quantity": 1}},
		})
		lines := s.List(entities.OrderLines, "fulfillmentId", uuid.MustParse(made["id"].(string)))
		require.Equal(t, want.revision.String(), shoptest.Plain(t, lines[0].Data)["revisionId"])
	}

	// 1000 pixels on 10.2 inches are below 100 DPI.
	id, version, err := s.save(product, version, front(layer("sun", sun, "1", 260)))
	require.NoError(t, err)
	_, err = s.do(entities.Designs, entities.ActionPublish, id, object{"version": version})
	shoptest.RequireError(t, err, 409, "")
	require.ErrorContains(t, err, "97 DPI")

	unused, _ := s.publish(product, version, front(layer("sun", sun, "1", 200)))
	s.must(entities.Revisions, entities.ActionRender, unused, object{"colors": []any{"White", "Black"}})
	s.Work()
	old, problems := s.images(unused)
	require.Empty(t, problems)

	// Only the images of revisions that were never approved go.
	s.age("pod_images", nil, 40)
	s.later()
	left, _ := s.images(unused)
	require.Empty(t, left)
	for _, url := range urls(old) {
		require.False(t, s.exists(url))
		require.False(t, s.exists(smallOf(url)))
	}
	kept, _ := s.images(revision)
	require.Len(t, kept, 3)
	for _, url := range urls(kept) {
		require.True(t, s.exists(url))
	}
}

// guest asks for a photo without an account.
func (s *studio) guest(workspace uuid.UUID, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/photos/{store}/{name}", s.Designs.ServePhoto)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequestWithContext(
		tenantctx.With(s.T.Context(), workspace), http.MethodGet, path, nil))
	return w
}

func smallOf(url string) string { return strings.TrimSuffix(url, ".jpg") + "-small.jpg" }

func urls(images []object) []string {
	var out []string
	for _, image := range images {
		out = append(out, image["url"].(string))
	}
	return out
}

func (s *studio) lineOf(order uuid.UUID) object {
	s.T.Helper()
	lines := s.List(entities.OrderLines, entities.OrderField, order)
	require.Len(s.T, lines, 1)
	return shoptest.Plain(s.T, lines[0].Data)
}

func TestAnImageThatFailsCanBeMadeAgain(t *testing.T) {
	s := newStudio(t, "media_fail", "front")
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil, "Red")
	sun := s.upload(square(t, 300, blue), false)
	revision, _ := s.publish(product, 0, front(layer("sun", sun, "1", 50)))
	key := "pictures/" + sun.String() + "/original.png"
	original := s.object(key)
	require.NoError(t, s.Files.Delete(t.Context(), s.Tenant, key))
	status := func() map[any]object {
		out := map[any]object{}
		images, _ := s.images(revision)
		for _, image := range images {
			out[image["kind"]] = image
		}
		return out
	}
	render := func() {
		s.must(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"Red"}})
		require.Eventually(t, func() bool {
			s.Work()
			return status()["print"]["status"] != "queued" && status()["mockup"]["status"] != "queued"
		}, testTimeout, testPause)
	}
	render()
	require.Equal(t, "failed", status()["print"]["status"])
	require.Equal(t, "an internal error occurred", status()["print"]["problem"])
	require.Equal(t, "done", status()["mockup"]["status"], "the preview is enough for a small mockup")

	require.NoError(t, s.Files.Put(t.Context(), s.Tenant, key, original, ""))
	render()
	require.Equal(t, "done", status()["print"]["status"])
}

// Nobody has to ask again after an outage, however long it was.
func TestImagesWaitForTheStorage(t *testing.T) {
	s := newStudio(t, "media_away", "front")
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil, "Red")
	revision, _ := s.publish(product, 0, front(layer("sun", s.upload(square(t, 300, blue), false), "1", 50)))
	s.must(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"Red"}})
	statuses := func() (all []any) {
		images, _ := s.images(revision)
		for _, image := range images {
			all = append(all, image["status"])
		}
		return all
	}
	s.Files.Away(true)
	for range 5 {
		s.later()
	}
	require.Equal(t, []any{"queued", "queued"}, statuses())
	s.Files.Away(false)
	s.later()
	require.Equal(t, []any{"done", "done"}, statuses())
}

func TestSeveralLayersNeedADrawing(t *testing.T) {
	s := newStudio(t, "media_drawing", "front")
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil)
	sun := s.upload(square(t, 50, blue), false)
	layers := []string{layer("a", sun, "1", 5), layer("b", sun, "0.5", 5)}
	id, version, err := s.save(product, 0, front(layers...))
	require.NoError(t, err)
	publish := func(drawn object) error {
		_, err := s.do(entities.Designs, entities.ActionPublish, id, object{"version": version, "drawn": drawn})
		return err
	}
	wrong := s.upload(square(t, 50, blue), true)
	require.Error(t, publish(nil))
	require.Error(t, publish(object{"front": sun}))
	require.Error(t, publish(object{"front": wrong}))

	var whole bytes.Buffer
	require.NoError(t, png.Encode(&whole, image.NewNRGBA(image.Rect(0, 0, 3600, 4800))))
	drawing := s.upload(whole.Bytes(), true)
	require.NoError(t, publish(object{"front": drawing}))
	require.Error(t, publish(object{"front": drawing}), "the design has a new version")
	_, _, err = s.save(product, s.List(entities.Designs, entities.ProductField, product)[0].Version,
		front(layer("a", drawing, "1", 5)))
	shoptest.RequireError(t, err, 422, "document", "a drawing is not a layer")

	// The drawing of a revision stays, the unused one goes.
	s.later()
	ids := []uuid.UUID{}
	for _, picture := range s.List(entities.Pictures, entities.StoreField, s.Store) {
		ids = append(ids, picture.ID)
	}
	require.ElementsMatch(t, []uuid.UUID{sun, drawing}, ids)
	require.False(t, s.exists("pictures/"+wrong.String()+"/original.png"))
	require.True(t, s.exists("pictures/"+drawing.String()+"/original.png"))
}

func TestALargePicture(t *testing.T) {
	s := newStudio(t, "media_large", "front")
	// More than one part: noise cannot be packed.
	noise := image.NewNRGBA(image.Rect(0, 0, 7000, 1100))
	random := rand.New(rand.NewPCG(1, 2))
	for at := range noise.Pix {
		noise.Pix[at] = byte(random.UintN(256)) | byte(at%4/3*255)
	}
	var file bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&file, noise))
	require.Greater(t, file.Len(), 16<<20)
	id := s.upload(file.Bytes(), false)
	picture := s.Get(entities.Pictures, id)
	require.Equal(t, "ready", picture["status"], picture["problem"])
	require.EqualValues(t, 6000, picture["workWidth"])
	sum := sha256.Sum256(file.Bytes())
	require.Equal(t, hex.EncodeToString(sum[:]), picture["sha256"])
	links := s.must(entities.Pictures, entities.ActionLinks, uuid.Nil, object{"ids": []any{id}})
	link := links["pictures"].([]any)[0].(object)
	require.EqualValues(t, 6000, link["workWidth"])
	work, err := png.DecodeConfig(bytes.NewReader(s.object(link["workUrl"].(string))))
	require.NoError(t, err)
	require.Equal(t, 6000, work.Width)

	// A print uses the work copy, and the original only when it is much larger than the shirt.
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil, "White")
	files := []string{link["workUrl"].(string), link["originalUrl"].(string)}
	var version any = 0
	for index, width := range []float64{300, 550} {
		other := files[1-index]
		kept := s.object(other)
		require.NoError(t, s.Files.Delete(t.Context(), s.Tenant, other))
		var revision uuid.UUID
		revision, version = s.publish(product, version, front(strings.Replace(layer("noise", id, "1", width),
			fmt.Sprintf(`"height":%g`, width), fmt.Sprintf(`"height":%g`, width*1100/7000), 1)))
		s.must(entities.Revisions, entities.ActionRender, revision, object{"colors": []any{"White"}})
		s.Work()
		images, _ := s.images(revision)
		for _, one := range images {
			if index == 0 || one["kind"] == "print" {
				require.Equal(t, "done", one["status"], one["problem"])
			}
		}
		require.NoError(t, s.Files.Put(t.Context(), s.Tenant, other, kept, ""))
	}
}

func TestDeletingAPicture(t *testing.T) {
	s := newStudio(t, "media_delete", "front")
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil)
	file := square(t, 50, blue)
	sun, moon := s.upload(file, false), s.upload(file, false)
	space := s.must(entities.Pictures, entities.ActionSpace, uuid.Nil, nil)
	require.EqualValues(t, 2*len(file), space["usedBytes"])
	require.EqualValues(t, 20<<30, space["maxBytes"])
	remove := func(id uuid.UUID) error {
		_, err := s.do(entities.Pictures, entities.ActionRemove, id, nil)
		return err
	}
	_, err := s.Run(s.As(roles.Viewer), entities.Pictures, entities.ActionRemove, moon, nil)
	shoptest.RequireError(t, err, 403, "")

	_, version, err := s.save(product, 0, front(layer("a", sun, "1", 5)))
	require.NoError(t, err)
	shoptest.RequireError(t, remove(sun), 409, "", "a design has it")
	require.NoError(t, remove(moon))
	s.Work()
	require.False(t, s.exists("pictures/"+moon.String()+"/original.png"))
	require.False(t, s.exists("pictures/"+moon.String()+"/preview.png"))
	_, _, err = s.save(product, version, front(layer("a", moon, "1", 5)))
	shoptest.RequireError(t, err, 422, "document")

	_, version = s.publish(product, version, front(layer("a", sun, "1", 5)))
	_, _, err = s.save(product, version, front())
	require.NoError(t, err)
	shoptest.RequireError(t, remove(sun), 409, "", "a revision has it")

	// The workspace is full.
	_, err = s.Pool.Exec(t.Context(), `UPDATE pod.pod_pictures SET bytes = $1`, 20<<30)
	require.NoError(t, err)
	_, err = s.do(entities.Pictures, entities.ActionUpload, uuid.Nil,
		object{"storeId": s.Store, "name": "x", "bytes": 5})
	shoptest.RequireError(t, err, 409, "")
	require.ErrorContains(t, err, "20 GB")
}

func TestSavingADesign(t *testing.T) {
	s := newStudio(t, "media_save", "front")
	product, _ := s.Product("tee", "t-shirt", "8", "20", nil)
	sun := s.upload(square(t, 50, blue), false)
	id, version, err := s.save(product, 0, front(layer("a", sun, "1", 5)))
	require.NoError(t, err)
	_, _, err = s.save(product, 0, front())
	shoptest.RequireError(t, err, 409, "", "somebody else began")
	same, next, err := s.save(product, version, front())
	require.NoError(t, err)
	require.Equal(t, id, same)
	_, _, err = s.save(product, version, front())
	shoptest.RequireError(t, err, 409, "", "an old window")
	_, err = s.do(entities.Designs, entities.ActionPublish, id, object{"version": next})
	shoptest.RequireError(t, err, 422, "document", "nothing to print")

	_, _, err = s.save(product, next, front(layer("a", uuid.New(), "1", 5)))
	shoptest.RequireError(t, err, 422, "document")
	_, _, err = s.save(uuid.New(), 0, front())
	shoptest.RequireError(t, err, 422, "productId")
	_, _, err = s.save(product, next, rawJSON(`{"version":2}`))
	shoptest.RequireError(t, err, 422, "document")
	template := s.template
	s.template = uuid.New()
	_, _, err = s.save(product, next, front())
	shoptest.RequireError(t, err, 422, "templateId")
	s.template = template

	// A picture of another store.
	other := s.Add(entities.Stores, object{"name": "Other"})
	main := s.Store
	s.Store, s.designer = other, s.Admin
	theirs := s.upload(square(t, 50, blue), false)
	_, _, err = s.save(product, next, front(layer("a", theirs, "1", 5)))
	shoptest.RequireError(t, err, 422, "document")
	s.Store = main
}

// onItsPage is the photos of a product as buyers see them. Its shop opens with the first call.
func (s *studio) onItsPage(product uuid.UUID) []media.Mockup {
	s.T.Helper()
	if s.Get(entities.Stores, s.Store)["shopAddress"] == nil {
		require.NoError(s.T, s.Set(entities.Stores, s.Store, object{"shopAddress": "studio"}))
		require.NoError(s.T, s.Move(entities.Stores, s.Store, "activate"))
	}
	if s.Get(entities.Products, product)["status"] == entities.Draft {
		require.NoError(s.T, s.Move(entities.Products, product, entities.ActivateProduct))
	}
	page := &showcase.Service{Databases: s.Router, Photos: s.Designs}
	r := httptest.NewRequestWithContext(tenantctx.With(s.T.Context(), s.Tenant), http.MethodGet, "/", nil)
	r.SetPathValue("shop", "studio")
	r.SetPathValue("id", product.String())
	list, one := httptest.NewRecorder(), httptest.NewRecorder()
	page.ServeShop(list, r)
	page.ServeProduct(one, r)
	var shop struct {
		Data struct {
			Products []struct {
				ID    uuid.UUID
				Photo *media.Mockup
			}
		}
	}
	var out struct {
		Data struct{ Photos []media.Mockup }
	}
	require.NoError(s.T, json.Unmarshal(list.Body.Bytes(), &shop))
	require.NoError(s.T, json.Unmarshal(one.Body.Bytes(), &out))
	require.Equal(s.T, 200, one.Code, one.Body.String())
	for _, listed := range shop.Data.Products {
		if listed.ID == product {
			require.Equal(s.T, &out.Data.Photos[0], listed.Photo, "the list shows the first photo")
		}
	}
	return out.Data.Photos
}
