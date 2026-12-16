package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

const maxBluePcapBytes int64 = 8 << 20

func validPcapHeader(data []byte) bool {
	if len(data) < 24 {
		return false
	}
	magic := data[:4]
	return bytes.Equal(magic, []byte{0xd4, 0xc3, 0xb2, 0xa1}) ||
		bytes.Equal(magic, []byte{0xa1, 0xb2, 0xc3, 0xd4}) ||
		bytes.Equal(magic, []byte{0x4d, 0x3c, 0xb2, 0xa1}) ||
		bytes.Equal(magic, []byte{0xa1, 0xb2, 0x3c, 0x4d})
}

func (s *Server) blueCreatePcapRequest(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		CaseID  *int64    `json:"case_id"`
		StartAt time.Time `json:"start_at"`
		EndAt   time.Time `json:"end_at"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	now := time.Now().UTC()
	if req.StartAt.IsZero() || req.EndAt.IsZero() || !req.EndAt.After(req.StartAt) ||
		req.EndAt.Sub(req.StartAt) > time.Hour || req.StartAt.Before(now.Add(-24*time.Hour)) ||
		req.EndAt.After(now.Add(5*time.Minute)) || (req.CaseID != nil && *req.CaseID <= 0) {
		writeErr(w, http.StatusBadRequest, "pcap request must be a valid interval of at most one hour within the last 24 hours")
		return
	}
	item, err := pg.CreateBluePcapRequest(r.Context(), assetID, req.CaseID, req.StartAt.UTC(), req.EndAt.UTC())
	if errors.Is(err, db.ErrBluePcapRequestUnavailable) {
		writeErr(w, http.StatusNotFound, "active asset or case not found")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) blueListAssetPcaps(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	items, err := pg.ListBluePcapFiles(r.Context(), assetID, nil)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) blueListCasePcaps(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	caseID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || caseID <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid case id")
		return
	}
	items, err := pg.ListBluePcapFiles(r.Context(), 0, &caseID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) blueListPcaps(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	limit, offset, ok := blueLimitOffset(w, r)
	if !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 200 {
		writeErr(w, http.StatusBadRequest, "packet search is too long")
		return
	}
	assetID, ok := blueQueryID(w, r, "asset_id")
	if !ok {
		return
	}
	items, total, err := pg.PageBluePcapFiles(r.Context(), query, assetID, limit, offset)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (s *Server) blueAgentPcap(w http.ResponseWriter, r *http.Request) {
	pg, agent, ok := s.authenticateBlueAgent(w, r)
	if !ok {
		return
	}
	if mediaType := strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]); mediaType != "application/vnd.tcpdump.pcap" && mediaType != "application/octet-stream" {
		writeErr(w, http.StatusUnsupportedMediaType, "pcap content type is required")
		return
	}
	requestID, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get("X-Artex-Pcap-Request-ID")), 10, 64)
	if err != nil || requestID <= 0 {
		writeErr(w, http.StatusBadRequest, "valid X-Artex-Pcap-Request-ID is required")
		return
	}
	startAt, startErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(r.Header.Get("X-Artex-Pcap-Start")))
	endAt, endErr := time.Parse(time.RFC3339Nano, strings.TrimSpace(r.Header.Get("X-Artex-Pcap-End")))
	if startErr != nil || endErr != nil || !endAt.After(startAt) || endAt.Sub(startAt) > time.Hour {
		writeErr(w, http.StatusBadRequest, "valid pcap start and end headers are required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBluePcapBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "pcap exceeds 8 MiB")
		return
	}
	if !validPcapHeader(data) {
		writeErr(w, http.StatusBadRequest, "body is not a supported pcap file")
		return
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	relative := filepath.Join(strconv.FormatInt(agent.AssetID, 10), fmt.Sprintf("%d-%s.pcap", requestID, digest[:16]))
	root := filepath.Join(s.m.dir, "blue-pcap")
	full := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		blueInternal(w, err)
		return
	}
	file, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		blueInternal(w, err)
		return
	}
	_, writeFailure := file.Write(data)
	closeErr := file.Close()
	if writeFailure != nil || closeErr != nil {
		_ = os.Remove(full)
		if writeFailure != nil {
			blueInternal(w, writeFailure)
		} else {
			blueInternal(w, closeErr)
		}
		return
	}
	item, err := pg.FulfillBluePcapRequest(r.Context(), requestID, agent.AssetID,
		startAt.UTC(), endAt.UTC(), int64(len(data)), digest, relative)
	if err != nil {
		_ = os.Remove(full)
		if errors.Is(err, db.ErrBluePcapRequestUnavailable) {
			writeErr(w, http.StatusConflict, "pcap request is unavailable or already fulfilled")
			return
		}
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) blueDownloadPcap(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid pcap id")
		return
	}
	item, err := pg.GetBluePcapFile(r.Context(), id)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if item == nil {
		writeErr(w, http.StatusNotFound, "pcap not found")
		return
	}
	root := filepath.Join(s.m.dir, "blue-pcap")
	full := filepath.Join(root, filepath.Clean(item.Path))
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		blueInternal(w, errors.New("stored pcap path escaped its root"))
		return
	}
	file, err := os.Open(full)
	if errors.Is(err, os.ErrNotExist) {
		writeErr(w, http.StatusNotFound, "pcap file is unavailable")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() != item.Size {
		writeErr(w, http.StatusConflict, "pcap file failed its size check")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.tcpdump.pcap")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"asset-%d-pcap-%d.pcap\"", item.AssetID, item.ID))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, filepath.Base(full), item.CreatedAt, file)
}
