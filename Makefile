ARTIFACT_NAME := server

build:
	@go build -o bin/${ARTIFACT_NAME}/${ARTIFACT_NAME} cmd/${ARTIFACT_NAME}/main.go

run-build:
	bin/${ARTIFACT_NAME}/${ARTIFACT_NAME}

dev:
	air --build.cmd "go build -o ./bin/${ARTIFACT_NAME}/${ARTIFACT_NAME} cmd/${ARTIFACT_NAME}/main.go" --build.bin "./bin/${ARTIFACT_NAME}/${ARTIFACT_NAME}"

test:
	@go test ./...

clean:
	@rm bin/${ARTIFACT_NAME}
