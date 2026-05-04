export namespace model {
	
	export class FileEntry {
	    id: number;
	    parentId: number;
	    name: string;
	    path: string;
	    fullPath: string;
	    ext: string;
	    isDir: boolean;
	    size: number;
	    modTime: number;
	    platform: string;
	    rootPath: string;
	    score: number;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.parentId = source["parentId"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.fullPath = source["fullPath"];
	        this.ext = source["ext"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.platform = source["platform"];
	        this.rootPath = source["rootPath"];
	        this.score = source["score"];
	    }
	}
	export class RootState {
	    rootPath: string;
	    platform: string;
	    fileCount: number;
	    lastUpdated: string;
	    status: string;
	    watcherState: string;
	
	    static createFrom(source: any = {}) {
	        return new RootState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rootPath = source["rootPath"];
	        this.platform = source["platform"];
	        this.fileCount = source["fileCount"];
	        this.lastUpdated = source["lastUpdated"];
	        this.status = source["status"];
	        this.watcherState = source["watcherState"];
	    }
	}
	export class IndexStats {
	    ready: boolean;
	    status: string;
	    watcherStatus: string;
	    progress: number;
	    lastEvent: string;
	    message: string;
	    scannedCount: number;
	    scanElapsedMs: number;
	    initialScan: boolean;
	    paused: boolean;
	    backgroundMode: boolean;
	    priority: string;
	    indexedFiles: number;
	    indexedFolders: number;
	    roots: RootState[];
	
	    static createFrom(source: any = {}) {
	        return new IndexStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.status = source["status"];
	        this.watcherStatus = source["watcherStatus"];
	        this.progress = source["progress"];
	        this.lastEvent = source["lastEvent"];
	        this.message = source["message"];
	        this.scannedCount = source["scannedCount"];
	        this.scanElapsedMs = source["scanElapsedMs"];
	        this.initialScan = source["initialScan"];
	        this.paused = source["paused"];
	        this.backgroundMode = source["backgroundMode"];
	        this.priority = source["priority"];
	        this.indexedFiles = source["indexedFiles"];
	        this.indexedFolders = source["indexedFolders"];
	        this.roots = this.convertValues(source["roots"], RootState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SearchRequest {
	    query: string;
	    limit: number;
	    offset: number;
	    type: string;
	    ext: string;
	    sort: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.query = source["query"];
	        this.limit = source["limit"];
	        this.offset = source["offset"];
	        this.type = source["type"];
	        this.ext = source["ext"];
	        this.sort = source["sort"];
	    }
	}
	export class SearchResponse {
	    query: string;
	    total: number;
	    elapsedMs: number;
	    items: FileEntry[];
	    indexedFiles: number;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.query = source["query"];
	        this.total = source["total"];
	        this.elapsedMs = source["elapsedMs"];
	        this.items = this.convertValues(source["items"], FileEntry);
	        this.indexedFiles = source["indexedFiles"];
	        this.status = source["status"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    theme: string;
	    language: string;
	    runInBackground: boolean;
	    launchAtStartup: boolean;
	    indexInBackground: boolean;
	    enableRealtime: boolean;
	    preferUSNOnWindows: boolean;
	    indexPriority: string;
	    indexRoots: string[];
	    excludePaths: string[];
	    resultLimit: number;
	    debounceMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.language = source["language"];
	        this.runInBackground = source["runInBackground"];
	        this.launchAtStartup = source["launchAtStartup"];
	        this.indexInBackground = source["indexInBackground"];
	        this.enableRealtime = source["enableRealtime"];
	        this.preferUSNOnWindows = source["preferUSNOnWindows"];
	        this.indexPriority = source["indexPriority"];
	        this.indexRoots = source["indexRoots"];
	        this.excludePaths = source["excludePaths"];
	        this.resultLimit = source["resultLimit"];
	        this.debounceMs = source["debounceMs"];
	    }
	}

}

