package container

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"log"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

type RunResponse = container.WaitResponse

// Run gives each submission a fresh, network-isolated container and discards it afterwards.
func Run(ctx context.Context, cli *client.Client, image string, command []string, files []File) (string, RunResponse, error) {
	pids := int64(128)
	created, err := cli.ContainerCreate(ctx, &container.Config{
		Image: image, Cmd: command, WorkingDir: "/workspace",
	}, &container.HostConfig{
		NetworkMode: "none",
		CapDrop:     []string{"ALL"},
		SecurityOpt: []string{"no-new-privileges"},
		Resources:   container.Resources{Memory: 512 << 20, NanoCPUs: 1_000_000_000, PidsLimit: &pids},
		LogConfig:   container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "256k", "max-file": "1"}},
	}, nil, nil, "")
	if err != nil {
		return "", RunResponse{}, err
	}
	ctn := created.ID
	defer func() {
		// A timed-out submission still needs to be killed.
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := cli.ContainerRemove(cleanup, ctn, container.RemoveOptions{Force: true, RemoveVolumes: true}); err != nil {
			log.Printf("remove grading container: %v", err)
		}
	}()
	archive, err := createTarArchive(files)
	if err != nil {
		return "", RunResponse{}, err
	}

	err = cli.CopyToContainer(ctx, ctn, "/", archive, container.CopyToContainerOptions{})
	if err != nil {
		return "", RunResponse{}, err
	}

	if err := cli.ContainerStart(ctx, ctn, container.StartOptions{}); err != nil {
		return "", RunResponse{}, err
	}

	statusCh, errCh := cli.ContainerWait(ctx, ctn, container.WaitConditionNotRunning)
	var status container.WaitResponse
	select {
	case err := <-errCh:
		if err != nil {
			return "", RunResponse{}, err
		}
	case status = <-statusCh:
	}

	logs, err := cli.ContainerLogs(ctx, ctn, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if err != nil {
		return "", RunResponse{}, err
	}
	defer logs.Close()

	var logBytes bytes.Buffer
	_, err = stdcopy.StdCopy(&logBytes, &logBytes, io.LimitReader(logs, 256<<10))
	if err != nil {
		return "", RunResponse{}, err
	}

	return logBytes.String(), status, nil
}

type File struct {
	Name    string
	Content string
}

// createTarArchive creates a tar archive from the provided files.
func createTarArchive(files []File) (*bytes.Buffer, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	defer tw.Close()

	for _, file := range files {
		header := &tar.Header{
			Name:    "workspace/" + file.Name,
			Size:    int64(len(file.Content)),
			Mode:    0644,
			ModTime: time.Now(),
		}

		if err := tw.WriteHeader(header); err != nil {
			return nil, err
		}

		if _, err := io.WriteString(tw, file.Content); err != nil {
			return nil, err
		}
	}

	return &buf, nil
}
