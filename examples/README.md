# Example report

`super-dungeon-delve.html` compares two web builds of
[Super Dungeon Delve](https://github.com/benc-uk/super-dungeon-delve) by Ben Coleman
(MIT license): the `docs` folder at commit `9c1564f` (1.0.0) and at `5084535` (1.0.1).
Download the file and open it in a browser.

The report holds file names and sizes only. None of the game's files are in this
repository.

To make it yourself:

```sh
git clone https://github.com/benc-uk/super-dungeon-delve
cd super-dungeon-delve
git worktree add ../old 9c1564f
git worktree add ../new 5084535
buildheft ../new/docs --base ../old/docs
```
