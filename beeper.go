package main

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
)

const (
	sampleRate = 44100
	// Частота тона "пика" в Гц.
	toneFreq = 800.0
	// Длительность одного "пика".
	beepDuration = 60 * time.Millisecond
	// Длительность плавного нарастания/затухания, чтобы избежать щелчков.
	fadeDuration = 4 * time.Millisecond

	// Интервалы между началами "пиков": от медленного к быстрому.
	startInterval = 750 * time.Millisecond
	endInterval   = 70 * time.Millisecond
	// За сколько времени интервал сокращается от start до end.
	rampDuration = 10 * time.Second
)

// beeper синтезирует поток аудио и проигрывает ускоряющиеся "пики".
// Реализует io.Reader: oto тянет из него семплы по мере необходимости.
type beeper struct {
	ctx    *oto.Context
	player *oto.Player

	enabled atomic.Bool
	// Текущий интервал между "пиками" в семплах (обновляется по мере ускорения).
	intervalSamples atomic.Int64

	mu                  sync.Mutex
	phase               float64 // фаза осциллятора в радианах
	samplesUntilBeep    int64   // сколько семплов до следующего "пика"
	beepSamplesLeft     int64   // сколько семплов текущего "пика" осталось
	beepSampleIndex     int64   // позиция внутри текущего "пика" (для fade)
	beepDurationSamples int64
	fadeSamples         int64

	stopRamp chan struct{}

	// beeped получает сигнал в момент начала каждого "пика" (для анимации UI).
	beeped chan struct{}
}

func newBeeper() (*beeper, error) {
	b := &beeper{
		beepDurationSamples: int64(beepDuration.Seconds() * sampleRate),
		fadeSamples:         int64(fadeDuration.Seconds() * sampleRate),
		beeped:              make(chan struct{}, 1),
	}
	b.intervalSamples.Store(intervalToSamples(startInterval))

	op := &oto.NewContextOptions{
		SampleRate:   sampleRate,
		ChannelCount: 1,
		Format:       oto.FormatSignedInt16LE,
	}
	ctx, ready, err := oto.NewContext(op)
	if err != nil {
		return nil, err
	}
	<-ready

	b.ctx = ctx
	b.player = ctx.NewPlayer(b)
	b.player.Play() // плеер играет всегда, но в выключенном состоянии выдаёт тишину
	return b, nil
}

func intervalToSamples(d time.Duration) int64 {
	return int64(d.Seconds() * sampleRate)
}

// start запускает последовательность ускоряющихся "пиков".
func (b *beeper) start() {
	if b.enabled.Swap(true) {
		return // уже запущено
	}

	b.mu.Lock()
	b.phase = 0
	b.samplesUntilBeep = 0 // первый "пик" сразу
	b.beepSamplesLeft = 0
	b.intervalSamples.Store(intervalToSamples(startInterval))
	b.mu.Unlock()

	b.stopRamp = make(chan struct{})
	go b.runRamp(b.stopRamp)
}

// stop прекращает "пиканье".
func (b *beeper) stop() {
	if !b.enabled.Swap(false) {
		return
	}
	if b.stopRamp != nil {
		close(b.stopRamp)
		b.stopRamp = nil
	}
}

func (b *beeper) isRunning() bool {
	return b.enabled.Load()
}

// runRamp плавно сокращает интервал между "пиками" в течение rampDuration,
// затем удерживает минимальный интервал до остановки.
func (b *beeper) runRamp(stop chan struct{}) {
	start := time.Now()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			progress := time.Since(start).Seconds() / rampDuration.Seconds()
			if progress > 1 {
				progress = 1
			}
			// Геометрическая интерполяция воспринимается на слух более линейно.
			cur := startInterval.Seconds() * math.Pow(endInterval.Seconds()/startInterval.Seconds(), progress)
			b.intervalSamples.Store(int64(cur * sampleRate))
		}
	}
}

// Read реализует io.Reader для oto: заполняет буфер 16-битными моно-семплами.
func (b *beeper) Read(buf []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	const bytesPerSample = 2
	n := len(buf) / bytesPerSample
	phaseStep := 2 * math.Pi * toneFreq / sampleRate

	for i := 0; i < n; i++ {
		var sample int16

		if b.enabled.Load() {
			if b.beepSamplesLeft > 0 {
				amp := b.envelope(b.beepSampleIndex)
				sample = int16(amp * 0.9 * math.Sin(b.phase) * math.MaxInt16)
				b.phase += phaseStep
				if b.phase > 2*math.Pi {
					b.phase -= 2 * math.Pi
				}
				b.beepSamplesLeft--
				b.beepSampleIndex++
			} else {
				b.samplesUntilBeep--
				if b.samplesUntilBeep <= 0 {
					b.beepSamplesLeft = b.beepDurationSamples
					b.beepSampleIndex = 0
					b.phase = 0
					b.samplesUntilBeep = b.intervalSamples.Load()
					// Сообщаем UI о новом "пике" (неблокирующе).
					select {
					case b.beeped <- struct{}{}:
					default:
					}
				}
			}
		}

		off := i * bytesPerSample
		buf[off] = byte(sample)
		buf[off+1] = byte(sample >> 8)
	}
	return n * bytesPerSample, nil
}

// envelope возвращает множитель громкости (0..1) с плавным fade in/out.
func (b *beeper) envelope(idx int64) float64 {
	if b.fadeSamples <= 0 {
		return 1
	}
	if idx < b.fadeSamples {
		return float64(idx) / float64(b.fadeSamples)
	}
	if rem := b.beepDurationSamples - idx; rem < b.fadeSamples {
		return float64(rem) / float64(b.fadeSamples)
	}
	return 1
}

func (b *beeper) close() {
	b.stop()
	if b.player != nil {
		b.player.Close()
	}
}
