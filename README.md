# termoji

`termoji` is a small Go library for rendering Buildkite-style `:emoji:` tokens in terminal output.

- Standard emoji are rendered as Unicode via `github.com/kyokomi/emoji/v2`.
- Buildkite custom emoji are rendered as inline images in iTerm2 and terminals that support the Kitty graphics protocol.
- Other terminals keep Buildkite custom emoji in their original `:name:` form.

## Install

```bash
go get github.com/buildkite/termoji
```

## Usage

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/buildkite/termoji"
)

func main() {
	renderer, err := termoji.New(termoji.Options{})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(renderer.Render("Deploying :buildkite: :rocket:"))

	writer := renderer.Writer(os.Stdout)
	if _, err := writer.Write([]byte("One line with :wave:\n")); err != nil {
		log.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		log.Fatal(err)
	}
}
```

## Example Command

An example CLI lives in `cmd/termoji`.

Render a single line:

```bash
go run ./cmd/termoji 'Deploying :buildkite: :rocket:'
```

Render streamed output from stdin:

```bash
some-command | go run ./cmd/termoji -stream
```
