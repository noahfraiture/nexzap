package container

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
)

// EnsureImage uses a cached release digest or waits for Docker to finish pulling it.
func EnsureImage(ctx context.Context, cli *client.Client, ref string) error {
	_, err := cli.ImageInspect(ctx, ref)
	if !errdefs.IsNotFound(err) {
		return err
	}

	stream, err := cli.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return err
	}
	defer stream.Close()

	// The daemon can return HTTP 200 and report a registry failure later in the stream.
	decoder := json.NewDecoder(stream)
	for {
		var event struct {
			Error string `json:"error"`
		}
		switch err := decoder.Decode(&event); {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		case event.Error != "":
			return errors.New(event.Error)
		}
	}
}
