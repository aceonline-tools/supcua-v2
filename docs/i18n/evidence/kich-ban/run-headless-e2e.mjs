import path from 'node:path';
import {createRequire} from 'node:module';
const require=createRequire(path.join(process.env.PLAYWRIGHT_DIR,'package.json'));
const {chromium}=require('playwright');const launch=chromium.launch.bind(chromium);chromium.launch=options=>launch({...options,headless:true});
const script=path.resolve(process.argv[2]);process.argv=['node',script,...process.argv.slice(3)];await import(script);
