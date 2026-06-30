package cache

const (
	// cacheWorkerNum 异步写入缓存的工作协程数
	cacheWorkerNum = 4

	// cacheJobQueueSize 待写入缓存任务队列大小
	cacheJobQueueSize = 512
)

// cacheJob 异步缓存写入任务
type cacheJob struct {
	cacheKey   string
	code       int
	body       []byte
	respHeader respHeader
}

var cacheJobChan = make(chan cacheJob, cacheJobQueueSize)

func initCacheWorkers() {
	for i := 0; i < cacheWorkerNum; i++ {
		go cacheWorker()
	}
}

func cacheWorker() {
	for job := range cacheJobChan {
		putCacheDirect(job.cacheKey, job.code, job.body, job.respHeader)
	}
}

// enqueueCache 将缓存写入任务提交到固定 worker 池
func enqueueCache(cacheKey string, code int, body []byte, respHeader respHeader) {
	if cacheKey == "" || body == nil {
		return
	}
	job := cacheJob{
		cacheKey:   cacheKey,
		code:       code,
		body:       body,
		respHeader: respHeader,
	}
	select {
	case cacheJobChan <- job:
	default:
		// 队列满时丢弃最旧任务，腾出空间给新任务
		select {
		case <-cacheJobChan:
		default:
		}
		// 再次尝试非阻塞入队；若仍失败（其它 goroutine 抢占了空位）则直接丢弃，
		// 始终不阻塞请求 goroutine（仅降低缓存命中率，不影响正确性）
		select {
		case cacheJobChan <- job:
		default:
		}
	}
}
