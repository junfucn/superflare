package pool

import "sync"

const templateMapCap = 48

var templateMapPool = sync.Pool{
	New: func() any { return make(map[string]any, templateMapCap) },
}

// GetTemplateMap 从池中取一个 map，用完后须调用 PutTemplateMap 归还。
func GetTemplateMap() map[string]any {
	return templateMapPool.Get().(map[string]any)
}

// PutTemplateMap 清空 map 并归还到池。
func PutTemplateMap(m map[string]any) {
	clear(m)
	templateMapPool.Put(m)
}
