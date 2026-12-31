// Package worker is put together by a generated file.
package worker

type Worker struct{ size int }

func New(size int) *Worker { return &Worker{size: size} }

func Size() int { return 2 }

func (w *Worker) Run() int { return w.size }
