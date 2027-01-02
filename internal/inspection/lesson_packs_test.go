package inspection

import (
	"github.com/qiyuanhuakai/deziroslides/internal/testpacks"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(testpacks.Run(m))
}
