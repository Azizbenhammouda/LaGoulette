package berth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type berthHandler struct {
	service BerthService
}

func NewBerthHandler(service BerthService) berthHandler {
	return berthHandler{service: service}
}

func (bh berthHandler) Create(w http.ResponseWriter, req *http.Request) {
	var input CreateBerthInput
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	berth, err := bh.service.Create(input)
	if err != nil {
		writeBerthError(w, err, "Failed to create berth")
		return
	}
	writeBerthJSON(w, http.StatusCreated, berth)
}

func (bh berthHandler) List(w http.ResponseWriter, req *http.Request) {
	berths, err := bh.service.List()
	if err != nil {
		http.Error(w, "Failed to retrieve berths", http.StatusInternalServerError)
		return
	}
	writeBerthJSON(w, http.StatusOK, berths)
}

func (bh berthHandler) ListAvailable(w http.ResponseWriter, req *http.Request) {
	berths, err := bh.service.ListAvailable()
	if err != nil {
		http.Error(w, "Failed to retrieve available berths", http.StatusInternalServerError)
		return
	}
	writeBerthJSON(w, http.StatusOK, berths)
}

func (bh berthHandler) Get(w http.ResponseWriter, req *http.Request) {
	id, ok := parseBerthID(w, req)
	if !ok {
		return
	}
	berth, err := bh.service.Get(id)
	if err != nil {
		writeBerthError(w, err, "Failed to retrieve berth")
		return
	}
	writeBerthJSON(w, http.StatusOK, berth)
}

func (bh berthHandler) Update(w http.ResponseWriter, req *http.Request) {
	id, ok := parseBerthID(w, req)
	if !ok {
		return
	}
	var input UpdateBerthInput
	if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if err := bh.service.Update(id, input); err != nil {
		writeBerthError(w, err, "Failed to update berth")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (bh berthHandler) Delete(w http.ResponseWriter, req *http.Request) {
	id, ok := parseBerthID(w, req)
	if !ok {
		return
	}
	if err := bh.service.Delete(id); err != nil {
		writeBerthError(w, err, "Failed to delete berth")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (bh berthHandler) ReserveBerth(w http.ResponseWriter, req *http.Request) {
	name, err := decodeBerthName(req.Body)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	berth, err := bh.service.ReserveBerth(name)
	if err != nil {
		writeBerthError(w, err, "Failed to reserve berth")
		return
	}
	writeBerthJSON(w, http.StatusCreated, berth)
}

func (bh berthHandler) GetReserve(w http.ResponseWriter, req *http.Request) {
	id, ok := parseBerthID(w, req)
	if !ok {
		return
	}
	berth, err := bh.service.GetReserve(id)
	if err != nil {
		writeBerthError(w, err, "Failed to retrieve reservation")
		return
	}
	writeBerthJSON(w, http.StatusOK, berth)
}

func (bh berthHandler) ReleaseBerth(w http.ResponseWriter, req *http.Request) {
	id, ok := parseBerthID(w, req)
	if !ok {
		return
	}
	berth, err := bh.service.ReleaseBerth(id)
	if err != nil {
		writeBerthError(w, err, "Failed to release berth")
		return
	}
	writeBerthJSON(w, http.StatusOK, berth)
}

func decodeBerthName(body io.Reader) (string, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	var name string
	if err := json.Unmarshal(data, &name); err == nil {
		return strings.TrimSpace(name), nil
	}
	var input struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &input); err != nil || strings.TrimSpace(input.Name) == "" {
		return "", errors.New("request must contain a berth name")
	}
	return strings.TrimSpace(input.Name), nil
}

func parseBerthID(w http.ResponseWriter, req *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(req.PathValue("id"))
	if err != nil {
		http.Error(w, "Invalid berth ID", http.StatusBadRequest)
		return uuid.Nil, false
	}
	return id, true
}

func writeBerthJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

func writeBerthError(w http.ResponseWriter, err error, internalMessage string) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, ErrBerthNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, ErrBerthNotAvailable), errors.Is(err, ErrBerthExists), errors.Is(err, ErrBerthOccupied):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, internalMessage, http.StatusInternalServerError)
	}
}
