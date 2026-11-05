"""Run the original JavaScript signing service on loopback with request logging disabled."""
import logging
import os
from pathlib import Path
import runpy
import sys

source = Path(sys.argv[1]).resolve()
os.chdir(source)
sys.path.insert(0,str(source))
os.environ['SIGN_TYPE'] = 'javascript'
os.environ['APP_ADDRESS'] = '127.0.0.1'
logging.disable(logging.CRITICAL)
runpy.run_path(str(source / 'app.py'),run_name='__main__')
