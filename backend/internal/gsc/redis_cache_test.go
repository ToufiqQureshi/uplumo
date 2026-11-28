package gsc

import (
	"testing"
	"time"
)

// RedisCache is the production Cache; this runs against the real Redis of CI
// (and a local one when TEST_REDIS_URL is set).
func TestRedisCacheBehavesLikeTheCacheTheRulesAssume(t *testing.T) {
	client := testRedis(t)
	cache := RedisCache{Client: client}
	prefix := "gsc-test:" + t.Name() + ":" + time.Now().Format("150405.000000000") + ":"
	ctx := t.Context()
	t.Cleanup(func() { _ = cache.Del(ctx, prefix+"a", prefix+"b", prefix+"n") })

	if value, ok, err := cache.Get(ctx, prefix+"a"); err != nil || ok || value != nil {
		t.Fatalf("miss = %q %v %v", value, ok, err)
	}
	if err := cache.Set(ctx, prefix+"a", []byte("one"), time.Minute); err != nil {
		t.Fatal(err)
	}
	values, err := cache.MGet(ctx, []string{prefix + "a", prefix + "b"})
	if err != nil || len(values) != 2 || string(values[0]) != "one" || values[1] != nil {
		t.Fatalf("mget = %q %v", values, err)
	}
	if got, err := cache.Incr(ctx, prefix+"n", 1, time.Hour); err != nil || got != 1 {
		t.Fatalf("incr = %d %v", got, err)
	}
	if got, _ := cache.Incr(ctx, prefix+"n", 2, time.Hour); got != 3 {
		t.Fatalf("incr by 2 = %d", got)
	}
	if got, _ := cache.Incr(ctx, prefix+"n", -1, time.Hour); got != 2 {
		t.Fatalf("decrement = %d", got)
	}
	if ttl := client.TTL(ctx, prefix+"n").Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatalf("counter lifetime = %v; a counter without one would live forever", ttl)
	}
	if err := cache.Del(ctx, prefix+"a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get(ctx, prefix+"a"); ok {
		t.Fatal("deleted key still readable")
	}
	if values, err := cache.MGet(ctx, nil); err != nil || values != nil {
		t.Fatalf("empty mget = %v %v", values, err)
	}
}

// With a real Redis behind the service a second click on the same address is
// answered from the cache, as with the in-memory cache.
func TestInspectIndexingOnRealRedis(t *testing.T) {
	client := testRedis(t)
	site := newSiteServer(t, nil)
	fake := &fakeGoogle{}
	service := newIndexingService(site, fake, RedisCache{Client: client})
	project := "project-redis-" + time.Now().Format("150405.000000000")
	address := site.URL + "/" + project
	t.Cleanup(func() {
		_ = client.Del(t.Context(), inspectionCacheKey(project, site.property(), address))
	})
	for range 2 {
		if _, err := service.InspectIndexing(t.Context(), "org-1", project, []string{address}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, inspect, _ := fake.counts(); inspect != 1 {
		t.Fatalf("two clicks made %d Google calls, want 1", inspect)
	}
}
