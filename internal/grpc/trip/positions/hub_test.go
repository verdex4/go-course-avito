package positions_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/verdex4/go-course-avito/internal/grpc/trip/positions"
	"github.com/verdex4/go-course-avito/internal/model"
)

func pos(lat float64) *model.TripPosition {
	return &model.TripPosition{
		TripID:      uuid.New(),
		Coordinates: model.Coordinates{Latitude: lat, Longitude: 30.0},
		RecordedAt:  time.Now(),
	}
}

func TestHub_ReceivesPositions(t *testing.T) {
	h := positions.NewHub()
	tripID := uuid.New()

	ch, unsub := h.Subscribe(tripID, 4)
	defer unsub()

	p := pos(59.9)
	h.Publish(tripID, p)

	select {
	case got := <-ch:
		assert.Equal(t, p.Coordinates.Latitude, got.Coordinates.Latitude)
	case <-time.After(time.Second):
		t.Fatal("не получили позицию")
	}
}

func TestHub_MultipleSubscribers(t *testing.T) {
	h := positions.NewHub()
	tripID := uuid.New()

	ch1, unsub1 := h.Subscribe(tripID, 4)
	ch2, unsub2 := h.Subscribe(tripID, 4)
	defer unsub1()
	defer unsub2()

	p := pos(55.7)
	h.Publish(tripID, p)

	for _, ch := range []<-chan *model.TripPosition{ch1, ch2} {
		select {
		case got := <-ch:
			assert.Equal(t, p.Coordinates.Latitude, got.Coordinates.Latitude)
		case <-time.After(time.Second):
			t.Fatal("не получили позицию у одного из подписчиков")
		}
	}
}

func TestHub_CloseTrip(t *testing.T) {
	h := positions.NewHub()
	tripID := uuid.New()

	ch, unsub := h.Subscribe(tripID, 4)
	defer unsub()

	h.CloseTrip(tripID)

	select {
	case _, ok := <-ch:
		require.False(t, ok, "канал должен быть закрыт")
	case <-time.After(time.Second):
		t.Fatal("канал не закрылся после CloseTrip")
	}
}

func TestHub_UnsubscribeStopsDelivery(t *testing.T) {
	h := positions.NewHub()
	tripID := uuid.New()

	ch, unsub := h.Subscribe(tripID, 4)
	unsub()

	h.Publish(tripID, pos(10.0))

	select {
	case _, ok := <-ch:
		assert.False(t, ok)
	default:
	}
}

func TestHub_SlowClient(t *testing.T) {
	h := positions.NewHub()
	tripID := uuid.New()

	ch, unsub := h.Subscribe(tripID, 1)
	defer unsub()

	for i := 0; i < 3; i++ {
		h.Publish(tripID, pos(float64(i)))
	}

	closed := false
	deadline := time.After(time.Second)
	for !closed {
		select {
		case _, ok := <-ch:
			if !ok {
				closed = true
			}
		case <-deadline:
			t.Fatal("канал не закрылся при переполнении буфера")
		}
	}
	assert.True(t, closed, "медленный клиент должен быть отключён")
}

func TestHub_OtherTripsNotAffected(t *testing.T) {
	h := positions.NewHub()
	tripA := uuid.New()
	tripB := uuid.New()

	chA, unsubA := h.Subscribe(tripA, 4)
	chB, unsubB := h.Subscribe(tripB, 4)
	defer unsubA()
	defer unsubB()

	h.Publish(tripA, pos(1.0))

	select {
	case <-chA:
	case <-time.After(time.Second):
		t.Fatal("не получили позицию для tripA")
	}

	select {
	case got := <-chB:
		t.Fatalf("tripB получил чужую позицию: %v", got)
	case <-time.After(50 * time.Millisecond):
	}
}
