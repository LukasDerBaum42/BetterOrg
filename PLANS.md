# GOAL OF THE PROJECT
This is a simple note/task app

It is inspired by obsidian, and GitHub issues/PR threads

Goals are:
- be as easy to use as poseble
- be readeble / writeble as plain text in a editor
- be porteble
- be minimal
- the code should be readeble and simple (simple meaning that you can figer out how the code works by reading it, and guessign)


# TODO
- [x] Better refrences
- [ ] Better indexing
- [ ] images and other files
- [ ] statistics
- [ ] improve tasks
- [ ] notifications
- [ ] CLI
- [ ] Discord bot



# better refrences
instead of refering to things by their id, there should be a more human readeble way.
this new one does not replace the old one to is an addition

the new system is relative, and should look like this:
- #t1-m2 this would be message 2 in thread 1.
- #t1-c2-m1 this is message 1 in comment 2 under thread 1.
- #c1-m3 this is message 3 in the first comment under the current thread.
- #m1 is the first massage in the current thread or comment.
and so on

You should also be able to mention user

# a more efficent way of indexing
do to the CLI there should be a better way to get all the meta data
without having to craule the entire filesystem.

this system is also used to track the data for the statistics and store pre-cached data.

it should be live updated but also be able to be regenerate from the rest of the data sored in the post themselves.

this new system should not replace the old system, it gets added on top

# images and other files
we need a way to upload images and embed the in massage

# statistics
a statistics system (something like obsidian).
a note graph that shows what thread refrences what other thread,
and maybe what the same for comments in a thread.

in addition to that we can track how many threads what a tage.
what tags are most likely to be together.
and what ever else maight be usefull.

# improved tasks
there should be a better way to track tasks.

something like a status:
- open
- inprogres
- closed
- finished)
we should also track when the status changed

also comments should also what titels and tages as they can be seen as someking of subtask

# notifications
something like:
- mentions
- status changes
- assingments
you'll figer it out

# CLI / Discord bot
I want a CLI that can be used in the terminal or via discord bot.

the CLI should be able to give you all tasks assinged to a user.
all tasks with a tag. Basicly the serach function

notifications

the abilety to print a message

assingen ppl to tasks
changes status or tags of a task

readout statistics

