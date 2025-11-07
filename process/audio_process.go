package process

import (
	"dev.onecall.vip/charlesli/tools_v2/log"
	"math"
	"sync"
)

type AudioProcessor struct {
	inputBuffer  []byte
	outputBuffer []byte
	segmentSize  int // 1600字节
	targetRate   int
	sourceRate   int
	inputSize    int
	outputSize   int
	resampler    *Resampler
	outputChan   chan []byte
	mu           sync.Mutex
}

func NewAudioProcessor() (*AudioProcessor, error) {
	resampler := NewResampler(8000, 16000)
	return &AudioProcessor{
		inputBuffer:  make([]byte, 0),
		outputBuffer: make([]byte, 0),
		targetRate:   16000,
		sourceRate:   8000,
		inputSize:    1600,
		outputSize:   3200,
		outputChan:   make(chan []byte, 10),
		resampler:    resampler,
	}, nil
}

func (p *AudioProcessor) ProcessIncomingData(data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.inputBuffer = append(p.inputBuffer, data...)
	for len(p.inputBuffer) >= p.inputSize {
		segment := make([]byte, p.inputSize)
		copy(segment, p.inputBuffer[:p.inputSize])
		p.inputBuffer = p.inputBuffer[p.inputSize:]
		output := p.resampler.Resample(segment)
		p.outputBuffer = append(p.outputBuffer, output...)
	}

	for len(p.outputBuffer) >= p.outputSize {
		output := make([]byte, p.outputSize)
		copy(output, p.outputBuffer[:p.outputSize])
		p.outputBuffer = p.outputBuffer[p.outputSize:]

		select {
		case p.outputChan <- output:
		default:
			log.Warn("output chan full")
		}
	}
	return nil
}

func (p *AudioProcessor) GetOutputChannel() <-chan []byte {
	return p.outputChan
}

type Resampler struct {
	ratio      float64
	filterSize int
}

func NewResampler(inputRate, outputRate int) *Resampler {
	return &Resampler{
		ratio:      float64(outputRate) / float64(inputRate),
		filterSize: 32,
	}
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1.0
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

func lanczos(x, a float64) float64 {
	if math.Abs(x) < a {
		return sinc(x) * sinc(x/a)
	}
	return 0
}

func (r *Resampler) Resample(input []byte) []byte {
	inputSamples := bytesToInt16(input)
	outputLen := int(float64(len(inputSamples)) * r.ratio)
	outputSamples := make([]int16, outputLen)
	a := float64(r.filterSize / 2)
	for i := range outputSamples {
		srcPos := float64(i) / r.ratio
		var sum float64
		var weightSum float64

		start := int(srcPos) - r.filterSize/2
		end := start + r.filterSize

		for j := start; j <= end; j++ {
			if j < 0 || j >= len(inputSamples) {
				continue
			}

			x := srcPos - float64(j)
			weight := lanczos(x, a)
			sum += float64(inputSamples[j]) * weight
			weightSum += weight
		}
		if weightSum != 0 {
			sum /= weightSum
		}

		// 限幅
		if sum > 32767 {
			sum = 32767
		} else if sum < -32768 {
			sum = -32768
		}

		outputSamples[i] = int16(sum)
	}
	return int16ToBytes(outputSamples)
}
func getSample(samples []int16, idx int) int16 {
	if idx < 0 {
		return samples[0]
	}
	if idx >= len(samples) {
		return samples[len(samples)-1]
	}
	return samples[idx]
}

func bytesToInt16(b []byte) []int16 {
	samples := make([]int16, len(b)/2)
	for i := range samples {
		samples[i] = int16(b[i*2]) | int16(b[i*2+1])<<8
	}
	return samples
}

func int16ToBytes(samples []int16) []byte {
	b := make([]byte, len(samples)*2)
	for i, s := range samples {
		b[i*2] = byte(s)
		b[i*2+1] = byte(s >> 8)
	}
	return b
}
