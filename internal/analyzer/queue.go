package analyzer

import "sync"

// dirTask is one directory waiting to be read.
type dirTask struct {
	path  string
	depth int
}

// dirQueue is a worker queue that closes once every enqueued directory has been
// processed. It also supports an explicit close for cancellation.
type dirQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []dirTask
	active int
	closed bool
}

func newDirQueue() *dirQueue {
	queue := &dirQueue{}
	queue.cond = sync.NewCond(&queue.mu)
	return queue
}

func (q *dirQueue) push(task dirTask) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return false
	}
	q.items = append(q.items, task)
	q.cond.Signal()
	return true
}

func (q *dirQueue) pop() (dirTask, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	for len(q.items) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.items) == 0 {
		return dirTask{}, false
	}

	last := len(q.items) - 1
	task := q.items[last]
	q.items = q.items[:last]
	q.active++
	return task, true
}

func (q *dirQueue) done() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.active--
	if q.active == 0 && len(q.items) == 0 {
		q.closed = true
		q.cond.Broadcast()
	}
}

func (q *dirQueue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.closed = true
	q.items = nil
	q.cond.Broadcast()
}
