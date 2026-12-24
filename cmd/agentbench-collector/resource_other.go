//go:build !linux && !darwin && !windows

package main

import (
	"context"
	"errors"
)

type resourceSampler struct{}

func newResourceSampler() *resourceSampler { return &resourceSampler{} }
func (s *resourceSampler) Sample(context.Context) (resourceSample, error) {
	return resourceSample{}, errors.New("host resource sampling is implemented for Linux, macOS and Windows")
}
