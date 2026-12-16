package main

import (
  "fmt"
  "thesisloom/internal/standards"
)

func main() {
  s := standards.NewStore()
  a := s.List()
  b := s.List()
  fmt.Println(len(a), len(b))
  for i := range a {
    if i >= len(b) { break }
    fmt.Printf("%s %d %q\n", a[i].ID, a[i].Chars, a[i].UpdatedAt)
  }
  blk1, _ := s.RenderPromptBlock(6000)
  blk2, _ := s.RenderPromptBlock(6000)
  fmt.Println(len(blk1), len(blk2), blk1 == blk2)
}
