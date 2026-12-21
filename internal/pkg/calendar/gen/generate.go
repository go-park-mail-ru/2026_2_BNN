package gen

//go:generate protoc -I ../../../.. --go_out=../../../.. --go_opt=module=bnn --go-grpc_out=../../../.. --go-grpc_opt=module=bnn ../../../../proto/calendar.proto
//go:generate go run go.uber.org/mock/mockgen -destination=../mocks/mocks.go -package=mocks bnn/internal/pkg/calendar/gen CalendarClient
