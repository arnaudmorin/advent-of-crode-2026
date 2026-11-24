# Day 13 — December 13, 2026

## The app

**merry-keys** — every key you type plays the next note of *We Wish You a Merry Christmas*. 🎵

Your shell runs in a PTY ([creack/pty](https://github.com/creack/pty)), untouched: what you type goes to it, what it prints comes back. But each keystroke also plays the next note of the song, verse and chorus, on a little music box synthesized on the fly. Type `ls`, and you've sung *"We wish"*. Write a commit message, and that's the first verse.

- The current lyric is shown in the terminal title: `🎵 Christ-`.
- The music box is a sine with a few harmonics and a long decay, mixed in real time and streamed to `pacat` (PulseAudio/PipeWire), `pw-cat` or `aplay`. The mixer stays only about 60 ms ahead of the clock, so each note plays right as you type, and fast typing lets notes ring together.
- No audio player? The terminal bell sings instead. 🔔
- `Ctrl-]` mutes (or unmutes) the music box, for the moments that need concentration.

The melody is the traditional one, in G, and it loops forever. Like Christmas songs in shops.

## Usage

```sh
go run .                  # your shell, in music
go run . -- vim notes.md  # any program
go run . -volume 0.3      # quieter
go run . -no-title        # leave the terminal title alone
```

`exit` your shell to come back.

It needs to make sound on **your** computer, so this one runs locally: over ssh, the music would play in a datacenter, for nobody.
