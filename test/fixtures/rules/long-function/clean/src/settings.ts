export function settings(fast: boolean) {
  return {
    added: {
      wait: fast ? 1 : 10,
      tries: 2,
    },
    removed: {
      wait: fast ? 2 : 20,
      tries: 3,
    },
    moved: {
      wait: fast ? 3 : 30,
      tries: 4,
    },
    swapped: {
      wait: fast ? 4 : 40,
      tries: 1,
    },
    cleared: {
      wait: fast ? 5 : 50,
      tries: 2,
    },
    failed: {
      wait: fast ? 6 : 60,
      tries: 3,
    },
    stopped: {
      wait: fast ? 7 : 70,
      tries: 4,
    },
    started: {
      wait: fast ? 8 : 80,
      tries: 1,
    },
    paused: {
      wait: fast ? 9 : 90,
      tries: 2,
    },
    resumed: {
      wait: fast ? 10 : 100,
      tries: 3,
    },
    lost: {
      wait: fast ? 11 : 110,
      tries: 4,
    },
    found: {
      wait: fast ? 12 : 120,
      tries: 1,
    },
    addedText: 'The job is added, if all goes well; for more, wait.',
    removedText: 'The job is removed, if all goes well; for more, wait.',
    movedText: 'The job is moved, if all goes well; for more, wait.',
    swappedText: 'The job is swapped, if all goes well; for more, wait.',
    clearedText: 'The job is cleared, if all goes well; for more, wait.',
    failedText: 'The job is failed, if all goes well; for more, wait.',
    stoppedText: 'The job is stopped, if all goes well; for more, wait.',
    startedText: 'The job is started, if all goes well; for more, wait.',
    pausedText: 'The job is paused, if all goes well; for more, wait.',
    resumedText: 'The job is resumed, if all goes well; for more, wait.',
    lostText: 'The job is lost, if all goes well; for more, wait.',
    foundText: 'The job is found, if all goes well; for more, wait.',
    sentText: 'The job is sent, if all goes well; for more, wait.',
    readText: 'The job is read, if all goes well; for more, wait.',
    writtenText: 'The job is written, if all goes well; for more, wait.',
    copiedText: 'The job is copied, if all goes well; for more, wait.',
    mergedText: 'The job is merged, if all goes well; for more, wait.',
    splitText: 'The job is split, if all goes well; for more, wait.',
    sortedText: 'The job is sorted, if all goes well; for more, wait.',
    checkedText: 'The job is checked, if all goes well; for more, wait.',
    signedText: 'The job is signed, if all goes well; for more, wait.',
    openedText: 'The job is opened, if all goes well; for more, wait.',
    closedText: 'The job is closed, if all goes well; for more, wait.',
    lockedText: 'The job is locked, if all goes well; for more, wait.',
    freedText: 'The job is freed, if all goes well; for more, wait.',
  };
}
