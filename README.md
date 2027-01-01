# AutoTyper

AutoTyper is a command-line tool designed to simulate user input in a terminal. It can be particularly useful for testing command-line applications, creating command-line application demos, or automating command input sequences.

![autotyper-demo](docs/img/autotyper-demo.gif)

## Features

- Simulate user input in a terminal environment.
- Customizable delay between characters and before/after commands.
- Support for various shell prompts: bash, cmd, or ps.
- Optional clearing of the screen between commands.
- Configure the username, hostname, and path in the prompt.

## Installation

You can install AutoTyper by downloading the appropriate archive (zip or tgz) from the [Releases page](https://github.com/bitcanon/autotyper/releases) and placing the executable binary anywhere in your PATH.

### Creating a release

Set `version` to the desired version and current build number (for example, `1.0.1 0`) and commit it. The version must not already have a local tag. With a clean worktree, Go, Git, tar, zip, and an authenticated GitHub CLI installed, run `script/release`. It runs the tests, increments and commits the build number, builds archives under `dist/`, tags and pushes the release, then publishes it on GitHub. Release binaries report the version and build number with `--version`.

`BINARY_NAME`, `OUTPUT_DIR`, and `GITHUB_REPOSITORY` can override the executable name, archive directory, and GitHub repository. An output directory inside the worktree must be Git-ignored. Existing archives are not overwritten. If a release fails after the version commit, inspect the commit, tag, and remote release before retrying.

## Usage

To use AutoTyper, you can run it with the following command:

```shell
autotyper [flags] <command>
```

### Input File

In the following examples (and the GIF above) we will use the following `commands.txt` file:

```shell
mactool extract 00:68:EB:A1:B2:C3 A0:F8:49:D4:E5:F6
mactool lookup 00:68:EB:A1:B2:C3 A0:F8:49:D4:E5:F6
```
These commands are executed one-by-one when `autotyper` is run.

### Examples

- Read commands from a file and simulate typing with a 25ms delay between characters:

  ```shell
  autotyper -i commands.txt --char-delay 25
  ```
  ![autotyper-example1](docs/img/autotyper-example1.gif)

- Use a different shell prompt (e.g., `bash`) and disable screen clearing:

  ```shell
  autotyper -i commands.txt --shell bash --no-cls
  ```
  ![autotyper-example2](docs/img/autotyper-example2.gif)

- Add a delay before and after each command:

  ```shell
  autotyper -i commands.txt --pre-delay 250 --post-delay 2000
  ```
  ![autotyper-example3](docs/img/autotyper-example3.gif)

- Customize the shell and path in the prompt:

  ```shell
  autotyper -i commands.txt --shell cmd --path A:\Floppy
  ```
  ![autotyper-example4](docs/img/autotyper-example4.gif)

- Customize the shell, username, hostname, and path in the prompt:

  ```shell
  autotyper -i commands.txt -p /sbin -s bash -u root -H box
  ```
  ![autotyper-example5](docs/img/autotyper-example5.gif)

- Simulate typing a command directly:

  ```shell
  autotyper ping one.one.one.one
  ```
  ![autotyper-example6](docs/img/autotyper-example6.gif)

- Use a pipe to read commands from stdin:

  ```shell
  cat commands.txt | autotyper
  ```
  ![autotyper-example7](docs/img/autotyper-example7.gif)

### Sessions and GIF recording (Linux/macOS/WSL)

Use `--exec` to start a real program in a terminal session and type the commands into it, then record the session as a GIF:

```shell
autotyper -i commands.txt --exec natt --gif demo.gif --frame macos
```

The GIF renderer ([agg](https://github.com/asciinema/agg)) is downloaded automatically on first use (checksum-verified, cached in your user cache directory), unless `agg` is already in your PATH. `--record demo.cast` also keeps the raw asciicast recording.
The GIF ends after the final `--post-delay`, before autotyper sends Ctrl-D to stop the session. A saved `.cast` still includes shutdown output. Increase `--post-delay` if the final command needs more time to finish.

GIF rendering requires a supported monospace font, such as DejaVu Sans Mono. On Debian/Ubuntu, install it with `sudo apt install fonts-dejavu-core` if the renderer cannot find a font.

Window titles use embedded sans-serif fonts with sizes and weights chosen to complement each frame style. They approximate native title bars without requiring OS-specific fonts.
Use `--title-font-size 24` to set the title size in pixels.

### Flags

- `--cols int` / `--rows int`: Terminal size for `--exec` sessions (default 100x28).
- `-e, --exec string`: Start this program in a terminal session and type the commands into it.
- `--frame string`: Draw the GIF inside a window: none, macos, gnome or windows (default "none").
- `--gif string`: Render the `--exec` session to a GIF file.
- `--record string`: Record the `--exec` session to an asciicast (.cast) file.
- `--title string`: Window title used with `--frame` (default: the `--exec` command).
- `--title-font-size int`: Window title font size in pixels, 1–28 (default: frame-specific size; 0 selects the default).
- `-c, --char-delay int`: Delay between each character in milliseconds (default 75).
- `--config string`: Configuration file path (default is $HOME/.autotyper.yaml).
- `-h, --help`: Display help information.
- `-H, --hostname string`: Hostname to print in the shell prompt (default "code").
- `-i, --input-file string`: Input file path.
- `-n, --no-cls`: Disable clearing the screen between commands.
- `-p, --path string`: Path to use in the prompt.
- `-D, --post-delay int`: Delay after each command in milliseconds (default 3500).
- `-d, --pre-delay int`: Delay before each command in milliseconds (default 500).
- `-s, --shell string`: Shell prompt to simulate: bash, cmd, or ps (default "ps").
- `-u, --username string`: Username to print in the shell prompt (default "bitcanon").
- `-v, --version`: Display the version of AutoTyper.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
