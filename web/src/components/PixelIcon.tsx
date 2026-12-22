// los iconos se dibujan punto por punto, como las letras de Monocraft
const drawings = {
  upload: [
    '....#....',
    '...###...',
    '..#####..',
    '.#######.',
    '...###...',
    '...###...',
    '#..###..#',
    '#.......#',
    '#########',
  ],
  pencil: [
    '......##.',
    '.....####',
    '....#.###',
    '...###.#.',
    '..#####..',
    '.#####...',
    '#.###....',
    '#..#.....',
    '###......',
  ],
  down: [
    '.........',
    '##.....##',
    '###...###',
    '.###.###.',
    '..#####..',
    '...###...',
    '....#....',
    '.........',
    '.........',
  ],
  up: [
    '.........',
    '.........',
    '....#....',
    '...###...',
    '..#####..',
    '.###.###.',
    '###...###',
    '##.....##',
    '.........',
  ],
  broken: [
    '.##...##.',
    '####.####',
    '###.#####',
    '####.####',
    '.##.####.',
    '..##.##..',
    '...###...',
    '....#....',
    '.........',
  ],
  download: [
    '...###...',
    '...###...',
    '...###...',
    '.#######.',
    '..#####..',
    '...###...',
    '#...#...#',
    '#.......#',
    '#########',
  ],
  trash: [
    '...###...',
    '#########',
    '.........',
    '.#######.',
    '.#.#.#.#.',
    '.#.#.#.#.',
    '.#.#.#.#.',
    '.#.#.#.#.',
    '.#######.',
  ],
  power: [
    '....#....',
    '.##.#.##.',
    '##..#..##',
    '#...#...#',
    '#...#...#',
    '#.......#',
    '##.....##',
    '.##...##.',
    '..#####..',
  ],
}

// PixelIcon mide 18px: dos por punto, para que los bordes queden nitidos. es
// decorativo, asi que el boton tiene que llevar su propio aria-label o texto
export function PixelIcon({ name }: { name: keyof typeof drawings }) {
  const path = drawings[name].flatMap((row, y) => [...row.matchAll(/#+/g)].map((run) => `M${run.index} ${y}h${run[0].length}v1h-${run[0].length}z`)).join('')
  return (
    <svg className="pixel-icon" width="18" height="18" viewBox="0 0 9 9" fill="currentColor" shapeRendering="crispEdges" aria-hidden="true">
      <path d={path} />
    </svg>
  )
}
