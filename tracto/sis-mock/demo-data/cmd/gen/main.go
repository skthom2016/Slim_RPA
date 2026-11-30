// Command gen generates the demo data from demo-data/scenario.json.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"tracto/sis-mock/internal/demogen"
	"tracto/sis-mock/internal/paths"
	"tracto/sis-mock/internal/scenario"
)

func main() {
	root := paths.Root()
	sp := flag.String("scenario", filepath.Join(root, "demo-data", "scenario.json"), "scenario file")
	out := flag.String("out", filepath.Join(root, "demo-data", "out"), "output folder")
	cfg := flag.String("config", filepath.Join(root, "config"), "folder for the configuration workbooks")
	flag.Parse()

	sc, err := scenario.Load(*sp)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if problems := sc.Validate(); len(problems) > 0 {
		fmt.Fprintln(os.Stderr, "the scenario is not consistent; run the validate command:")
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "  -", p)
		}
		os.Exit(1)
	}
	files, err := demogen.Generate(sc, *out, *cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	for _, f := range files {
		fmt.Println(f)
	}
	fmt.Printf("generated %d files\n", len(files))
}
