# TermTyper build targets. Run from the repository root.
#
# The Windows desktop client needs a C toolchain for CGO. When make runs from
# a plain shell, put gcc on PATH first, for example:
#   PATH := C:/msys64/mingw64/bin;$(PATH)

BINARY := steam-client.exe

# asyncpreemptoff avoids rare async-preemption crashes inside the graphics and
# audio drivers Ebitengine calls into.
DESKTOP_LDFLAGS := -X=runtime.godebugDefault=asyncpreemptoff=1

.PHONY: windows desktop test vet clean

# windows builds the standalone desktop client.
windows:
	CGO_ENABLED=1 go build -ldflags="$(DESKTOP_LDFLAGS)" -o $(BINARY) ./cmd/steam-client

# desktop is an alias for windows.
desktop: windows

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
