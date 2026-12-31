# Guide

A job is a function and its arguments. The queue runs one job at a time and keeps the rest in the order they came.

A job that fails goes back to the end of the queue, three times at most.

A job that takes longer than a minute is stopped.

The queue forgets a job once it is done; what the job returned goes to whoever waits for it.
