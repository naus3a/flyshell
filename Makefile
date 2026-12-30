# flyshell and flyeye.
#
#   make          both
#   make flyshell just her
#   make eye      just the window
#   make check    formatting, vet and a build, over both modules
#   make clean
#
# flyeye is a module of its own, because it needs cgo and GLFW and she should
# not: she is the part that runs unattended for weeks and ought to build
# anywhere with nothing but a Go toolchain. The cost is that `go build ./...`
# at the root does not reach into flyeye, which is most of what this file is
# for.
#
# On Linux, flyeye needs the X11 and GL headers to compile GLFW:
#   apt install libgl1-mesa-dev xorg-dev        (Debian, Ubuntu)
#   dnf install mesa-libGL-devel libX11-devel libXcursor-devel \
#               libXi-devel libXinerama-devel libXrandr-devel libXxf86vm-devel
# On macOS the Xcode command line tools are enough.
#
# flyshell stays at the top of the repo on purpose: it looks for flybrain
# beside its own executable and then in ../flybrain/flybrain, so moving the
# binary moves where it expects to find her brain.

GO ?= go

# Never let a build wander off to download a different compiler. If something
# in the tree wants a newer Go than the one installed, say so immediately
# rather than fetching 200 MB over the gallery wifi the night before a show.
# flyeye/go.mod pins its own go directive, which is what makes module
# selection choose dependency versions that fit the toolchain instead of
# raising the requirement to suit the newest.
export GOTOOLCHAIN = local

SHELL_SRC := $(wildcard *.go)
EYE_SRC   := $(wildcard flyeye/*.go)

# flyshell and flyeye/flyeye are real files, so they are not phony: make then
# rebuilds them only when something they are made of has changed. `eye` is an
# alias, because a phony target may not share a name with the file it builds.
.PHONY: all eye check fmt vet tidy clean

all: flyshell flyeye/flyeye

eye: flyeye/flyeye

flyshell: $(SHELL_SRC) go.mod
	$(GO) build -o $@ .

flyeye/flyeye: $(EYE_SRC) flyeye/go.sum
	cd flyeye && $(GO) build -o flyeye .

# Fetch what the sources import. This depends on the sources and not just on
# go.mod, because adding an import to a .go file is what changes the dependency
# list, and go.mod is not touched until tidy runs. The touch is there because
# tidy leaves go.sum alone when nothing changed, which would otherwise make
# this run on every single build.
flyeye/go.sum: flyeye/go.mod $(EYE_SRC)
	cd flyeye && $(GO) mod tidy
	@touch $@

tidy:
	$(GO) mod tidy
	cd flyeye && $(GO) mod tidy

fmt:
	@bad=`gofmt -l .`; \
	if [ -n "$$bad" ]; then echo "needs gofmt:"; echo "$$bad"; exit 1; fi
	@echo "formatting ok"

vet:
	$(GO) vet ./...
	cd flyeye && $(GO) vet ./...

check: fmt vet all
	@echo "all good"

clean:
	rm -f flyshell flyeye/flyeye