package services

import (
	"context"
	"nexzap/internal/services/container"
	"strings"
	"time"

	generated "nexzap/internal/db/generated"

	"github.com/docker/docker/client"
)

// ExerciseService bounds parallel submissions sent to the dedicated grading engine.
type ExerciseService struct {
	cli   *client.Client
	slots chan struct{}
}

func NewExerciseService() (*ExerciseService, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &ExerciseService{cli: cli, slots: make(chan struct{}, 2)}, nil
}

type Correction = generated.FindSubmissionDataRow

// RunTest executes the provided files in test mode for a given language.
func (s *ExerciseService) RunTest(correction Correction, payload string) (string, container.RunResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return "", container.RunResponse{}, ctx.Err()
	}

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

	return container.Run(ctx, s.cli, correction.DockerImage, strings.Fields(correction.Command), files)
}

// Cleanup closes the connection to the grading engine.
func (s *ExerciseService) Cleanup() error {
	return s.cli.Close()
}
