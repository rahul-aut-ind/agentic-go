package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

func labelAnswers(ctx context.Context, cfg *config.Config, opts *options) error {
	path := opts.resultsFile
	if path == "" {
		files, err := filepath.Glob(filepath.Join(resultsDir, "*.json"))
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return errors.New("no results yet, run make evaluate-agent first")
		}
		path = slices.Max(files)
	}
	report := &domain.EvaluationReport{}
	if err := jsonfile.Load(path, report); err != nil {
		return err
	}
	var targets map[string]domain.Target
	if err := jsonfile.Load(targetsFile, &targets); err != nil {
		return err
	}
	service, err := newService(ctx, cfg)
	if err != nil {
		return err
	}
	fmt.Println("labeling", path)
	err = service.LabelAnswers(ctx, report, opts.answers, os.Stdin, func() error { return jsonfile.Save(path, report) })
	if err != nil {
		return err
	}
	agreed, err := service.CompareLabels(ctx, report, targets)
	if err != nil {
		return err
	}
	if !agreed {
		return errMissed
	}
	return nil
}
