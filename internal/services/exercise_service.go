package services

import (
	"context"
	"fmt"
	"nexzap/internal/services/container"
	"os"
	"strings"
	"time"

	generated "nexzap/internal/db/generated"

	"github.com/docker/docker/client"
)

// ExerciseService bounds parallel submissions sent to the dedicated grading engine.
type ExerciseService struct {
	cli           *client.Client
	slots         chan struct{}
	releaseImages map[string]string
}

func NewExerciseService() (*ExerciseService, error) {
	// Unpackaged development builds use the local image names from the tutorials.
	var images map[string]string
	goImage, rustImage := os.Getenv("NEXZAP_GO_IMAGE"), os.Getenv("NEXZAP_RUST_IMAGE")
	if goImage != "" || rustImage != "" {
		if goImage == "" || rustImage == "" {
			return nil, fmt.Errorf("both release grader images must be configured")
		}
		images = map[string]string{"gotest": goImage, "rusttest": rustImage}
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &ExerciseService{cli: cli, slots: make(chan struct{}, 2), releaseImages: images}, nil
}

type Correction = generated.FindSubmissionDataRow

// RunTest executes the provided files in test mode for a given language.
func (s *ExerciseService) RunTest(parent context.Context, correction Correction, payload string) (string, container.RunResponse, error) {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return "", container.RunResponse{}, ctx.Err()
	}

	image := correction.DockerImage
	if s.releaseImages != nil {
		var ok bool
		image, ok = s.releaseImages[image]
		if !ok {
			return "", container.RunResponse{}, fmt.Errorf("unknown release grader %q", correction.DockerImage)
		}
		// A cold registry pull has its own deadline. The exercise still gets 45 seconds.
		pullCtx, stop := context.WithTimeout(parent, 3*time.Minute)
		err := container.EnsureImage(pullCtx, s.cli, image)
		stop()
		if err != nil {
			return "", container.RunResponse{}, fmt.Errorf("prepare grading image: %w", err)
		}
	}
	runCtx, stop := context.WithTimeout(parent, 45*time.Second)
	defer stop()
	files := []container.File{}
	for i, name := range correction.FilesName {
		if name != correction.SubmissionName {
			files = append(files, container.File{
				Name:    correction.FilesName[i],
				Content: correction.FilesContent[i],
			})
		}
	}
	files = append(files, container.File{
		Name:    correction.SubmissionName,
		Content: payload,
	})

	return container.Run(runCtx, s.cli, image, strings.Fields(correction.Command), files)
}

// Cleanup closes the connection to the grading engine.
func (s *ExerciseService) Cleanup() error {
	return s.cli.Close()
}
