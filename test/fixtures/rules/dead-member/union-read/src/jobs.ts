export class ImportJob {
    run(times = 1): void {
        console.log('import', times);
    }
}

export class ExportJob {
    run(times = 1): void {
        console.log('export', times);
    }
}
