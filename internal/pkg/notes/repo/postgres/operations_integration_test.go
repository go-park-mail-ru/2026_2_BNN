package postgres_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
)

func TestBlockOperationsMergeConflictAndReplay(t *testing.T) {
	h := newCollaborationHTTP(t)
	initial := h.seedBlocks()
	require.Positive(t, initial.OrderVersion)
	require.Positive(t, initial.Blocks[0].Version)
	path := "/notes/" + h.noteID.String() + "/operations"
	firstReq := operationRequest(initial, updateOperation(initial.Blocks[0], "A changed"))
	secondReq := operationRequest(initial, updateOperation(initial.Blocks[1], "B changed"))
	first := h.call(http.MethodPost, path, h.editor, firstReq)
	require.Equal(t, 200, first.Code, first.Body.String())
	second := h.call(http.MethodPost, path, h.owner, secondReq)
	require.Equal(t, 200, second.Code, second.Body.String())
	current := h.snapshot()
	require.JSONEq(t, "{\"type\":\"text\",\"text\":\"A changed\"}", string(current.Blocks[0].Content))
	require.JSONEq(t, "{\"type\":\"text\",\"text\":\"B changed\"}", string(current.Blocks[1].Content))
	require.Equal(t, initial.OrderVersion, current.OrderVersion)
	stale := h.call(http.MethodPost, path, h.owner, operationRequest(initial, updateOperation(initial.Blocks[0], "stale")))
	require.Equal(t, 409, stale.Code, stale.Body.String())
	var conflict api.NoteOperationConflict
	require.NoError(t, json.Unmarshal(stale.Body.Bytes(), &conflict))
	require.Equal(t, current.Version, conflict.CurrentVersion)
	require.Equal(t, initial.Blocks[0].ID, uuid.UUID(conflict.ConflictingBlockIds[0]))

	replay := h.call(http.MethodPost, path, h.editor, firstReq)
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, first.Body.String(), replay.Body.String())
	require.Equal(t, current.Version, h.snapshot().Version)
	changed := firstReq
	changed.Operations = []notes.NoteOperation{updateOperation(initial.Blocks[0], "different body")}
	reused := h.call(http.MethodPost, path, h.editor, changed)
	require.Equal(t, 409, reused.Code, reused.Body.String())
	require.NoError(t, json.Unmarshal(reused.Body.Bytes(), &conflict))
	require.Equal(t, "note_operation_request_reused", conflict.Code)

	id := uuid.NewV4()
	insert := operationRequest(current, notes.NoteOperation{Type: "insert_block", BlockID: id, AfterBlockID: &current.Blocks[0].ID, Content: []byte("{\"type\":\"text\",\"text\":\"new\"}")})
	inserted := h.call(http.MethodPost, path, h.editor, insert)
	require.Equal(t, 200, inserted.Code, inserted.Body.String())
	require.Equal(t, 200, h.call(http.MethodPost, path, h.editor, insert).Code)
	withNew := h.snapshot()
	require.Len(t, withNew.Blocks, 3)
	require.Equal(t, id, withNew.Blocks[1].ID)

	moveVersion := withNew.Blocks[1].Version
	move := operationRequest(withNew, notes.NoteOperation{Type: "move_block", BlockID: id, ExpectedBlockVersion: &moveVersion, AfterBlockID: &initial.Blocks[1].ID})
	require.Equal(t, 200, h.call(http.MethodPost, path, h.editor, move).Code)
	moved := h.snapshot()
	require.Equal(t, id, moved.Blocks[2].ID)
	deleteVersion := moved.Blocks[1].Version
	remove := operationRequest(moved, notes.NoteOperation{Type: "delete_block", BlockID: moved.Blocks[1].ID, ExpectedBlockVersion: &deleteVersion})
	require.Equal(t, 200, h.call(http.MethodPost, path, h.editor, remove).Code)
	afterDelete := h.snapshot()
	require.Len(t, afterDelete.Blocks, 2)
	require.Equal(t, 403, h.call(http.MethodPost, path, h.viewer, operationRequest(afterDelete, updateOperation(afterDelete.Blocks[0], "viewer"))).Code)
	atomic := operationRequest(afterDelete, updateOperation(afterDelete.Blocks[0], "must roll back"), updateOperation(initial.Blocks[1], "deleted"))
	require.Equal(t, 409, h.call(http.MethodPost, path, h.editor, atomic).Code)
	require.Equal(t, afterDelete.Version, h.snapshot().Version)
	require.Equal(t, string(afterDelete.Blocks[0].Content), string(h.snapshot().Blocks[0].Content))

	// Content updates remain compatible with an intervening order change.
	compatible := operationRequest(current, updateOperation(current.Blocks[0], "after reorder"))
	compatible.ExpectedOrderVersion = nil
	require.Equal(t, 200, h.call(http.MethodPost, path, h.owner, compatible).Code)

	// Reusing a deleted ID creates a different block revision.
	latest := h.snapshot()
	recreate := operationRequest(latest, notes.NoteOperation{Type: "insert_block", BlockID: initial.Blocks[1].ID, Content: []byte("{\"text\":\"recreated\"}")})
	require.Equal(t, 200, h.call(http.MethodPost, path, h.owner, recreate).Code)
	oldBlock := operationRequest(initial, updateOperation(initial.Blocks[1], "old reference"))
	require.Equal(t, 409, h.call(http.MethodPost, path, h.editor, oldBlock).Code)
}

func TestConcurrentBlockOperations(t *testing.T) {
	for _, sameBlock := range []bool{false, true} {
		name := "different blocks"
		if sameBlock {
			name = "same block"
		}
		t.Run(name, func(t *testing.T) {
			h := newCollaborationHTTP(t)
			initial := h.seedBlocks()
			second := 1
			if sameBlock {
				second = 0
			}
			requests := []notes.ApplyOperationsRequest{
				operationRequest(initial, updateOperation(initial.Blocks[0], "first")),
				operationRequest(initial, updateOperation(initial.Blocks[second], "second")),
			}
			results := make(chan int, 2)
			start := make(chan struct{})
			for _, request := range requests {
				go func(req notes.ApplyOperationsRequest) {
					<-start
					results <- h.call(http.MethodPost, "/notes/"+h.noteID.String()+"/operations", h.editor, req).Code
				}(request)
			}
			close(start)
			counts := map[int]int{}
			for range 2 {
				counts[<-results]++
			}
			if sameBlock {
				require.Equal(t, map[int]int{200: 1, 409: 1}, counts)
			} else {
				require.Equal(t, map[int]int{200: 2}, counts)
			}
		})
	}
}

func TestUpdateDeleteOperationsConflict(t *testing.T) {
	h := newCollaborationHTTP(t)
	initial := h.seedBlocks()
	v := initial.Blocks[0].Version
	update := operationRequest(initial, updateOperation(initial.Blocks[0], "update"))
	remove := operationRequest(initial, notes.NoteOperation{Type: "delete_block", BlockID: initial.Blocks[0].ID, ExpectedBlockVersion: &v})
	results := make(chan int, 2)
	start := make(chan struct{})
	for _, request := range []notes.ApplyOperationsRequest{update, remove} {
		go func(req notes.ApplyOperationsRequest) {
			<-start
			results <- h.call(http.MethodPost, "/notes/"+h.noteID.String()+"/operations", h.editor, req).Code
		}(request)
	}
	close(start)
	counts := map[int]int{}
	for range 2 {
		counts[<-results]++
	}
	require.Equal(t, map[int]int{200: 1, 409: 1}, counts)
}
