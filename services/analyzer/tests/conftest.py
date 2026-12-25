"""Puts the analyzer root on sys.path so every suite imports its modules the way the image does."""

import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
