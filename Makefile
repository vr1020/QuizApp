GO ?= go
.PHONY: build windows ui

build: ui
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/quiz-night .

windows: ui
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -o bin/QuizNight.exe .

ui:
	npm --prefix react-quiz run build
